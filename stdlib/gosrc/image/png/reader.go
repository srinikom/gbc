// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package png implements a PNG image decoder and encoder.
//
// The PNG specification is at https://www.w3.org/TR/PNG/.
//
// GBC standard library (M82 T3): Go 1.26.2's source, lowered by go run
// ./stdlib/lower (docs/design/0081-image.md decisions 4 and 6). Edits:
//   - The decoder borrows its reader (//gbc:borrows); the CRC is a
//     uint32 updated with crc32.Update (Go: a hash.Hash32).
//   - The IDAT chunks are read through an idatReader (Go's decoder.Read)
//     that borrows the stream, with its state behind a mutex (io.Reader's
//     Read takes a shared receiver), and inflated by a zreader: Go's
//     zlib.Reader over flatecore with the stream passed to each call
//     (zlib.NewReader owns its stream in GBC); zlib's and flate's error
//     values and texts are kept; the idatReader records a FormatError
//     or UnsupportedError it returns (pngErr), and an error the IDAT
//     decoding returns with that text is that error again (retype), as
//     Go's inflater returns the reader's error itself.
//   - The palette keeps all 256 entries Go's PLTE parsing makes (palette)
//     with Go's length beside it (npal): Go reslices a pixel's palette up
//     to its capacity, which GBC cannot do for interface elements; each
//     image gets its own copy (0081 decision 5).
//   - Codec registration (register_gbc.go) registers a codec object with
//     image.RegisterCodec (decision 4).
//   - Encoder: see writer.go.
package png

import (
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"gbc/stdlib/gosrc/internal/flatecore"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"image"
	"image/color"
	"io"
	"sync"
)

// Color type, as per the PNG spec.
const (
	ctGrayscale      = 0
	ctTrueColor      = 2
	ctPaletted       = 3
	ctGrayscaleAlpha = 4
	ctTrueColorAlpha = 6
)

// A cb is a combination of color type and bit depth.
const (
	cbInvalid = iota
	cbG1
	cbG2
	cbG4
	cbG8
	cbGA8
	cbTC8
	cbP1
	cbP2
	cbP4
	cbP8
	cbTCA8
	cbG16
	cbGA16
	cbTC16
	cbTCA16
)

func cbPaletted(cb int) bool {
	return cbP1 <= cb && cb <= cbP8
}

func cbTrueColor(cb int) bool {
	return cb == cbTC8 || cb == cbTC16
}

// Filter type, as per the PNG spec.
const (
	ftNone    = 0
	ftSub     = 1
	ftUp      = 2
	ftAverage = 3
	ftPaeth   = 4
	nFilter   = 5
)

// Interlace type.
const (
	itNone  = 0
	itAdam7 = 1
)

// interlaceScan defines the placement and size of a pass for Adam7 interlacing.
type interlaceScan struct {
	xFactor, yFactor, xOffset, yOffset int
}

// interlacing defines Adam7 interlacing, with 7 passes of reduced images.
// See https://www.w3.org/TR/PNG/#8Interlace
var interlacing = []interlaceScan{
	{8, 8, 0, 0},
	{8, 8, 4, 0},
	{4, 8, 0, 4},
	{4, 4, 2, 0},
	{2, 4, 0, 2},
	{2, 2, 1, 0},
	{1, 2, 0, 1},
}

// Decoding stage.
// The PNG specification says that the IHDR, PLTE (if present), tRNS (if
// present), IDAT and IEND chunks must appear in that order. There may be
// multiple IDAT chunks, and IDAT chunks must be sequential (i.e. they may not
// have any other chunks between them).
// https://www.w3.org/TR/PNG/#5ChunkOrdering
const (
	dsStart = iota
	dsSeenIHDR
	dsSeenPLTE
	dsSeentRNS
	dsSeenIDAT
	dsSeenIEND
)

const pngHeader = "\x89PNG\r\n\x1a\n"

//gbc:borrows
type decoder struct {
	r             io.Reader
	img           image.Image
	crc           uint32 // GBC: crc32.Update
	width, height int
	depth         int
	palette       color.Palette // GBC: 256 entries (Go's backing array)
	npal          int           // GBC: Go's len(d.palette)
	cb            int
	stage         int
	idatLength    uint32
	tmp           [3 * 256]byte
	interlace     int

	// useTransparent and transparent are used for grayscale and truecolor
	// transparency, as opposed to palette transparency.
	useTransparent bool
	transparent    [6]byte
}

// A FormatError reports that the input is not a valid PNG.
type FormatError string

func (e FormatError) Error() string { return "png: invalid format: " + string(e) }

var chunkOrderError = FormatError("chunk out of order")

// An UnsupportedError reports that the input uses a valid but unimplemented PNG feature.
type UnsupportedError string

func (e UnsupportedError) Error() string { return "png: unsupported feature: " + string(e) }

func (d *decoder) parseIHDR(length uint32) error {
	if length != 13 {
		return FormatError("bad IHDR length")
	}
	if _, err := io.ReadFull(d.r, d.tmp[:13]); err != nil {
		return err
	}
	d.crc = crc32.Update(d.crc, crc32.IEEETable, d.tmp[:13])
	if d.tmp[10] != 0 {
		return UnsupportedError("compression method")
	}
	if d.tmp[11] != 0 {
		return UnsupportedError("filter method")
	}
	if d.tmp[12] != itNone && d.tmp[12] != itAdam7 {
		return FormatError("invalid interlace method")
	}
	d.interlace = int(d.tmp[12])

	w := int32(binary.BigEndian.Uint32(d.tmp[0:4]))
	h := int32(binary.BigEndian.Uint32(d.tmp[4:8]))
	if w <= 0 || h <= 0 {
		return FormatError("non-positive dimension")
	}
	nPixels64 := int64(w) * int64(h)
	nPixels := int(nPixels64)
	if nPixels64 != int64(nPixels) {
		return UnsupportedError("dimension overflow")
	}
	// There can be up to 8 bytes per pixel, for 16 bits per channel RGBA.
	if nPixels != (nPixels*8)/8 {
		return UnsupportedError("dimension overflow")
	}

	d.cb = cbInvalid
	d.depth = int(d.tmp[8])
	switch d.depth {
	case 1:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG1
		case ctPaletted:
			d.cb = cbP1
		}
	case 2:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG2
		case ctPaletted:
			d.cb = cbP2
		}
	case 4:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG4
		case ctPaletted:
			d.cb = cbP4
		}
	case 8:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG8
		case ctTrueColor:
			d.cb = cbTC8
		case ctPaletted:
			d.cb = cbP8
		case ctGrayscaleAlpha:
			d.cb = cbGA8
		case ctTrueColorAlpha:
			d.cb = cbTCA8
		}
	case 16:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG16
		case ctTrueColor:
			d.cb = cbTC16
		case ctGrayscaleAlpha:
			d.cb = cbGA16
		case ctTrueColorAlpha:
			d.cb = cbTCA16
		}
	}
	if d.cb == cbInvalid {
		return UnsupportedError(fmt.Sprintf("bit depth %d, color type %d", d.tmp[8], d.tmp[9]))
	}
	d.width, d.height = int(w), int(h)
	return d.verifyChecksum()
}

func (d *decoder) parsePLTE(length uint32) error {
	np := int(length / 3) // The number of palette entries.
	if length%3 != 0 || np <= 0 || np > 256 || np > 1<<uint(d.depth) {
		return FormatError("bad PLTE length")
	}
	n, err := io.ReadFull(d.r, d.tmp[:3*np])
	if err != nil {
		return err
	}
	d.crc = crc32.Update(d.crc, crc32.IEEETable, d.tmp[:n])
	switch d.cb {
	case cbP1, cbP2, cbP4, cbP8:
		d.palette = make(color.Palette, 256)
		for i := 0; i < np; i++ {
			d.palette[i] = color.RGBA{d.tmp[3*i+0], d.tmp[3*i+1], d.tmp[3*i+2], 0xff}
		}
		for i := np; i < 256; i++ {
			// Initialize the rest of the palette to opaque black. The spec (section
			// 11.2.3) says that "any out-of-range pixel value found in the image data
			// is an error", but some real-world PNG files have out-of-range pixel
			// values. We fall back to opaque black, the same as libpng 1.5.13;
			// ImageMagick 6.5.7 returns an error.
			d.palette[i] = color.RGBA{0x00, 0x00, 0x00, 0xff}
		}
		d.npal = np // GBC: Go's d.palette = d.palette[:np]
	case cbTC8, cbTCA8, cbTC16, cbTCA16:
		// As per the PNG spec, a PLTE chunk is optional (and for practical purposes,
		// ignorable) for the ctTrueColor and ctTrueColorAlpha color types (section 4.1.2).
	default:
		return FormatError("PLTE, color type mismatch")
	}
	return d.verifyChecksum()
}

func (d *decoder) parsetRNS(length uint32) error {
	switch d.cb {
	case cbG1, cbG2, cbG4, cbG8, cbG16:
		if length != 2 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc = crc32.Update(d.crc, crc32.IEEETable, d.tmp[:n])

		copy(d.transparent[:], d.tmp[:length])
		switch d.cb {
		case cbG1:
			d.transparent[1] *= 0xff
		case cbG2:
			d.transparent[1] *= 0x55
		case cbG4:
			d.transparent[1] *= 0x11
		}
		d.useTransparent = true

	case cbTC8, cbTC16:
		if length != 6 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc = crc32.Update(d.crc, crc32.IEEETable, d.tmp[:n])

		copy(d.transparent[:], d.tmp[:length])
		d.useTransparent = true

	case cbP1, cbP2, cbP4, cbP8:
		if length > 256 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc = crc32.Update(d.crc, crc32.IEEETable, d.tmp[:n])

		if d.npal < n {
			d.npal = n // GBC: Go's d.palette = d.palette[:n]
		}
		for i := 0; i < n; i++ {
			rgba := d.palette[i].(color.RGBA)
			d.palette[i] = color.NRGBA{rgba.R, rgba.G, rgba.B, d.tmp[i]}
		}

	default:
		return FormatError("tRNS, color type mismatch")
	}
	return d.verifyChecksum()
}

// idatReader presents one or more IDAT chunks as one continuous stream (minus the
// intermediate chunk headers and footers). If the PNG data looked like:
//
//	... len0 IDAT xxx crc0 len1 IDAT yy crc1 len2 IEND crc2
//
// then this reader presents xxxyy. For well-formed PNG data, the decoder state
// immediately before the first Read call is that d.r is positioned between the
// first IDAT and xxx, and the decoder state immediately after the last Read
// call is that d.r is positioned between yy and crc1.
//
// (GBC: Go's decoder.Read; it borrows the stream and keeps the CRC,
// the chunk's remaining length and its scratch bytes behind a mutex.)
//
//gbc:borrows
type idatReader struct {
	r  io.Reader
	mu sync.Mutex //gbc:guards s
	s  idatState
}

// idatState is an idatReader's state (GBC: behind idatReader.mu).
type idatState struct {
	crc        uint32
	idatLength uint32
	tmp        [8]byte
	// failed is a copy of the FormatError or UnsupportedError Read
	// returned (GBC: flatecore returns a stored error again as a copy
	// with its text only; retype gives it back its type)
	failed error
}

// newIdatReader returns an idatReader reading r, in an IDAT chunk with
// length bytes left whose CRC so far is crc.
func newIdatReader(r io.Reader, crc, length uint32) *idatReader {
	return &idatReader{r: r, s: idatState{crc: crc, idatLength: length}}
}

func (d *idatReader) Read(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.s.read(d.r, p)
	if c := pngErr(err); c != nil {
		d.s.failed = c
	}
	return n, err
}

// decode is d.decodeIDAT(d) (GBC: a borrowing struct's constructor
// result is used through its methods).
func (src *idatReader) decode(d *decoder) (image.Image, int, error) {
	img, n, err := d.decodeIDAT(src)
	if err != nil {
		err = src.retype(err)
	}
	return img, n, err
}

// retype returns the png error Read returned when err is the inflater's
// copy of it (the same text), else err (GBC: Go's inflater returns the
// reader's error itself; only an error Read returned is retyped, never
// one of the caller's reader with the same text).
func (d *idatReader) retype(err error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.s.failed != nil && err.Error() == d.s.failed.Error() {
		return pngErr(d.s.failed)
	}
	return err
}

// pngErr returns a copy of err when it is a FormatError or an
// UnsupportedError, else nil.
//
//gbc:param err=ref
func pngErr(err error) error {
	if e, ok := err.(FormatError); ok {
		v := string(e)
		return FormatError(v)
	}
	if e, ok := err.(UnsupportedError); ok {
		v := string(e)
		return UnsupportedError(v)
	}
	return nil
}

// state returns the CRC and the remaining length of the current chunk.
func (d *idatReader) state() (crc, length uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.crc, d.s.idatLength
}

//gbc:param r=ref
func (d *idatState) read(r io.Reader, p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for d.idatLength == 0 {
		// We have exhausted an IDAT chunk. Verify the checksum of that chunk.
		if err := verifyChecksum(r, d.crc, d.tmp[:4]); err != nil {
			return 0, err
		}
		// Read the length and chunk type of the next chunk, and check that
		// it is an IDAT chunk.
		if _, err := io.ReadFull(r, d.tmp[:8]); err != nil {
			return 0, err
		}
		d.idatLength = binary.BigEndian.Uint32(d.tmp[:4])
		if string(d.tmp[4:8]) != "IDAT" {
			return 0, FormatError("not enough pixel data")
		}
		d.crc = crc32.Update(0, crc32.IEEETable, d.tmp[4:8])
	}
	if int(d.idatLength) < 0 {
		return 0, UnsupportedError("IDAT chunk length overflow")
	}
	n, err := r.Read(p[:min(len(p), int(d.idatLength))])
	d.crc = crc32.Update(d.crc, crc32.IEEETable, p[:n])
	d.idatLength -= uint32(n)
	return n, err
}

// zreader is Go's zlib.Reader (compress/zlib's GBC readState) over the
// IDAT stream, which is passed to each call (GBC: zlib.NewReader owns
// its stream).
type zreader struct {
	in      flatecore.Input
	f       flatecore.Decompressor
	digest  hash.Hash32
	err     error
	scratch [4]byte
}

// reset reads the zlib header (zlib.NewReader).
//
//gbc:param src=ref
func (z *zreader) reset(src io.Reader) error {
	z.in.Reset(src)
	// Read the header (RFC 1950 section 2.2.).
	_, z.err = z.in.ReadFull(src, z.scratch[0:2])
	if z.err != nil {
		if z.err == io.EOF {
			z.err = io.ErrUnexpectedEOF
		}
		return z.stickyErr()
	}
	h := binary.BigEndian.Uint16(z.scratch[:2])
	if (z.scratch[0]&0x0f != 8) || (z.scratch[0]>>4 > 7) || (h%31 != 0) {
		z.err = zlib.ErrHeader
		return z.stickyErr()
	}
	haveDict := z.scratch[1]&0x20 != 0
	if haveDict {
		_, z.err = z.in.ReadFull(src, z.scratch[0:4])
		if z.err != nil {
			if z.err == io.EOF {
				z.err = io.ErrUnexpectedEOF
			}
			return z.stickyErr()
		}
		checksum := binary.BigEndian.Uint32(z.scratch[:4])
		if checksum != adler32.Checksum([]byte{}) {
			z.err = zlib.ErrDictionary
			return z.stickyErr()
		}
	}
	z.f.Reset([]byte{})
	z.digest = adler32.New()
	return nil
}

// read is zlib's Read.
//
//gbc:param src=ref
func (z *zreader) read(src io.Reader, p []byte) (int, error) {
	if z.err != nil {
		return 0, z.stickyErr()
	}

	var n int
	var derr error
	n, derr = z.f.Read(&z.in, src, p)
	z.err = convErr(derr)
	z.digest.Write(p[0:n])
	if z.err != io.EOF {
		// In the normal case we return here.
		return n, z.stickyErr()
	}

	// Finished file; check checksum.
	if _, err := z.in.ReadFull(src, z.scratch[0:4]); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		z.err = err
		return n, z.stickyErr()
	}
	// ZLIB (RFC 1950) is big-endian, unlike GZIP (RFC 1952).
	checksum := binary.BigEndian.Uint32(z.scratch[:4])
	if checksum != z.digest.Sum32() {
		z.err = zlib.ErrChecksum
		return n, z.stickyErr()
	}
	return n, io.EOF
}

// readFull is io.ReadFull of the inflated stream.
//
//gbc:param src=ref
func (z *zreader) readFull(src io.Reader, buf []byte) (n int, err error) {
	for n < len(buf) && err == nil {
		var nn int
		nn, err = z.read(src, buf[n:])
		n += nn
	}
	if n >= len(buf) {
		err = nil
	} else if n > 0 && err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// stickyErr returns z.err again (dupErr); an error of the idatReader
// gets its png type back in idatReader.decode (retype).
func (z *zreader) stickyErr() error {
	//gbc:take
	err, keep := dupErr(z.err)
	z.err = keep
	return err
}

// convErr gives flatecore's errors flate's types.
func convErr(err error) error {
	if e, ok := err.(flatecore.CorruptInputError); ok {
		v := int64(e)
		return flate.CorruptInputError(v)
	}
	if e, ok := err.(flatecore.InternalError); ok {
		v := string(e)
		return flate.InternalError(v)
	}
	return err
}

// dupErr splits a stored error into the one a call that fails again
// returns and the one kept for the next call (GBC: an error has one
// owner), as compress/zlib's.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF, io.ErrUnexpectedEOF
	case err == io.ErrNoProgress:
		return io.ErrNoProgress, io.ErrNoProgress
	case err == zlib.ErrChecksum:
		return zlib.ErrChecksum, zlib.ErrChecksum
	case err == zlib.ErrDictionary:
		return zlib.ErrDictionary, zlib.ErrDictionary
	case err == zlib.ErrHeader:
		return zlib.ErrHeader, zlib.ErrHeader
	}
	if e, ok := err.(flate.CorruptInputError); ok {
		v := int64(e)
		return flate.CorruptInputError(v), flate.CorruptInputError(v)
	}
	if e, ok := err.(flate.InternalError); ok {
		v := string(e)
		return flate.InternalError(v), flate.InternalError(v)
	}
	keep = errors.New(err.Error())
	return err, keep
}

// decode decodes the IDAT data into an image.
func (d *decoder) decode() (image.Image, error) {
	// GBC: the IDAT stream is an idatReader, which takes over the CRC
	// and the chunk's remaining length and gives them back.
	src := newIdatReader(d.r, d.crc, d.idatLength)
	img, n, err := src.decode(d)
	d.crc, d.idatLength = src.state()
	if err != nil {
		return nil, err
	}
	if n != 0 || d.idatLength != 0 {
		return nil, FormatError("too much pixel data")
	}
	return img, nil
}

// decodeIDAT is Go's decode over the IDAT stream src (GBC).
//
//gbc:param src=ref
func (d *decoder) decodeIDAT(src io.Reader) (image.Image, int, error) {
	var r zreader
	err := r.reset(src)
	if err != nil {
		return nil, 0, err
	}
	var img image.Image
	if d.interlace == itNone {
		img, err = d.readImagePass(&r, src, 0, false)
		if err != nil {
			return nil, 0, err
		}
	} else if d.interlace == itAdam7 {
		// Allocate a blank image of the full size.
		img, err = d.readImagePass(&r, src, 0, true)
		if err != nil {
			return nil, 0, err
		}
		for pass := 0; pass < 7; pass++ {
			imagePass, err := d.readImagePass(&r, src, pass, false)
			if err != nil {
				return nil, 0, err
			}
			if imagePass != nil {
				d.mergePassInto(img, imagePass, pass)
			}
		}
	}

	// Check for EOF, to verify the zlib checksum.
	n := 0
	var one [1]byte
	for i := 0; n == 0 && err == nil; i++ {
		if i == 100 {
			return nil, 0, io.ErrNoProgress
		}
		n, err = r.read(src, one[:])
	}
	if err != nil && err != io.EOF {
		return nil, 0, FormatError(err.Error())
	}
	return img, n, nil // GBC: decode checks n and the chunk's length
}

// readImagePass reads a single image pass, sized according to the pass number.
//
// (GBC: r is the inflater over the IDAT stream src; img is made from
// the one pixel variable set at the end, as Go's img and the typed
// variable alias one image.)
//
//gbc:param src=ref
func (d *decoder) readImagePass(r *zreader, src io.Reader, pass int, allocateOnly bool) (image.Image, error) {
	bitsPerPixel := 0
	pixOffset := 0
	var (
		gray     *image.Gray
		rgba     *image.RGBA
		paletted *image.Paletted
		nrgba    *image.NRGBA
		gray16   *image.Gray16
		rgba64   *image.RGBA64
		nrgba64  *image.NRGBA64
	)
	width, height := d.width, d.height
	if d.interlace == itAdam7 && !allocateOnly {
		p := interlacing[pass]
		// Add the multiplication factor and subtract one, effectively rounding up.
		width = (width - p.xOffset + p.xFactor - 1) / p.xFactor
		height = (height - p.yOffset + p.yFactor - 1) / p.yFactor
		// A PNG image can't have zero width or height, but for an interlaced
		// image, an individual pass might have zero width or height. If so, we
		// shouldn't even read a per-row filter type byte, so return early.
		if width == 0 || height == 0 {
			return nil, nil
		}
	}
	switch d.cb {
	case cbG1, cbG2, cbG4, cbG8:
		bitsPerPixel = d.depth
		if d.useTransparent {
			nrgba = image.NewNRGBA(image.Rect(0, 0, width, height))
		} else {
			gray = image.NewGray(image.Rect(0, 0, width, height))
		}
	case cbGA8:
		bitsPerPixel = 16
		nrgba = image.NewNRGBA(image.Rect(0, 0, width, height))
	case cbTC8:
		bitsPerPixel = 24
		if d.useTransparent {
			nrgba = image.NewNRGBA(image.Rect(0, 0, width, height))
		} else {
			rgba = image.NewRGBA(image.Rect(0, 0, width, height))
		}
	case cbP1, cbP2, cbP4, cbP8:
		bitsPerPixel = d.depth
		paletted = image.NewPaletted(image.Rect(0, 0, width, height), d.paletteCopy(d.npal))
	case cbTCA8:
		bitsPerPixel = 32
		nrgba = image.NewNRGBA(image.Rect(0, 0, width, height))
	case cbG16:
		bitsPerPixel = 16
		if d.useTransparent {
			nrgba64 = image.NewNRGBA64(image.Rect(0, 0, width, height))
		} else {
			gray16 = image.NewGray16(image.Rect(0, 0, width, height))
		}
	case cbGA16:
		bitsPerPixel = 32
		nrgba64 = image.NewNRGBA64(image.Rect(0, 0, width, height))
	case cbTC16:
		bitsPerPixel = 48
		if d.useTransparent {
			nrgba64 = image.NewNRGBA64(image.Rect(0, 0, width, height))
		} else {
			rgba64 = image.NewRGBA64(image.Rect(0, 0, width, height))
		}
	case cbTCA16:
		bitsPerPixel = 64
		nrgba64 = image.NewNRGBA64(image.Rect(0, 0, width, height))
	}
	if allocateOnly {
		return pick(gray, rgba, paletted, nrgba, gray16, rgba64, nrgba64), nil
	}
	bytesPerPixel := (bitsPerPixel + 7) / 8

	// The +1 is for the per-row filter type, which is at cr[0].
	rowSize := 1 + (int64(bitsPerPixel)*int64(width)+7)/8
	if rowSize != int64(int(rowSize)) {
		return nil, UnsupportedError("dimension overflow")
	}
	// cr and pr are the bytes for the current and previous row.
	cr := make([]uint8, rowSize)
	pr := make([]uint8, rowSize)

	for y := 0; y < height; y++ {
		// Read the decompressed bytes.
		_, err := r.readFull(src, cr)
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, FormatError("not enough pixel data")
			}
			return nil, err
		}

		// Apply the filter.
		ft := cr[0] // GBC: read before cdat lends cr
		cdat := cr[1:]
		pdat := pr[1:]
		switch ft {
		case ftNone:
			// No-op.
		case ftSub:
			for i := bytesPerPixel; i < len(cdat); i++ {
				cdat[i] += cdat[i-bytesPerPixel]
			}
		case ftUp:
			for i, p := range pdat {
				cdat[i] += p
			}
		case ftAverage:
			// The first column has no column to the left of it, so it is a
			// special case. We know that the first column exists because we
			// check above that width != 0, and so len(cdat) != 0.
			for i := 0; i < bytesPerPixel; i++ {
				cdat[i] += pdat[i] / 2
			}
			for i := bytesPerPixel; i < len(cdat); i++ {
				cdat[i] += uint8((int(cdat[i-bytesPerPixel]) + int(pdat[i])) / 2)
			}
		case ftPaeth:
			filterPaeth(cdat, pdat, bytesPerPixel)
		default:
			return nil, FormatError("bad filter type")
		}

		// Convert from bytes to colors.
		switch d.cb {
		case cbG1:
			if d.useTransparent {
				ty := d.transparent[1]
				for x := 0; x < width; x += 8 {
					b := cdat[x/8]
					for x2 := 0; x2 < 8 && x+x2 < width; x2++ {
						ycol := (b >> 7) * 0xff
						acol := uint8(0xff)
						if ycol == ty {
							acol = 0x00
						}
						nrgba.SetNRGBA(x+x2, y, color.NRGBA{ycol, ycol, ycol, acol})
						b <<= 1
					}
				}
			} else {
				for x := 0; x < width; x += 8 {
					b := cdat[x/8]
					for x2 := 0; x2 < 8 && x+x2 < width; x2++ {
						gray.SetGray(x+x2, y, color.Gray{(b >> 7) * 0xff})
						b <<= 1
					}
				}
			}
		case cbG2:
			if d.useTransparent {
				ty := d.transparent[1]
				for x := 0; x < width; x += 4 {
					b := cdat[x/4]
					for x2 := 0; x2 < 4 && x+x2 < width; x2++ {
						ycol := (b >> 6) * 0x55
						acol := uint8(0xff)
						if ycol == ty {
							acol = 0x00
						}
						nrgba.SetNRGBA(x+x2, y, color.NRGBA{ycol, ycol, ycol, acol})
						b <<= 2
					}
				}
			} else {
				for x := 0; x < width; x += 4 {
					b := cdat[x/4]
					for x2 := 0; x2 < 4 && x+x2 < width; x2++ {
						gray.SetGray(x+x2, y, color.Gray{(b >> 6) * 0x55})
						b <<= 2
					}
				}
			}
		case cbG4:
			if d.useTransparent {
				ty := d.transparent[1]
				for x := 0; x < width; x += 2 {
					b := cdat[x/2]
					for x2 := 0; x2 < 2 && x+x2 < width; x2++ {
						ycol := (b >> 4) * 0x11
						acol := uint8(0xff)
						if ycol == ty {
							acol = 0x00
						}
						nrgba.SetNRGBA(x+x2, y, color.NRGBA{ycol, ycol, ycol, acol})
						b <<= 4
					}
				}
			} else {
				for x := 0; x < width; x += 2 {
					b := cdat[x/2]
					for x2 := 0; x2 < 2 && x+x2 < width; x2++ {
						gray.SetGray(x+x2, y, color.Gray{(b >> 4) * 0x11})
						b <<= 4
					}
				}
			}
		case cbG8:
			if d.useTransparent {
				ty := d.transparent[1]
				for x := 0; x < width; x++ {
					ycol := cdat[x]
					acol := uint8(0xff)
					if ycol == ty {
						acol = 0x00
					}
					nrgba.SetNRGBA(x, y, color.NRGBA{ycol, ycol, ycol, acol})
				}
			} else {
				copy(gray.Pix[pixOffset:], cdat)
				pixOffset += gray.Stride
			}
		case cbGA8:
			for x := 0; x < width; x++ {
				ycol := cdat[2*x+0]
				nrgba.SetNRGBA(x, y, color.NRGBA{ycol, ycol, ycol, cdat[2*x+1]})
			}
		case cbTC8:
			if d.useTransparent {
				i, j := pixOffset, 0 // GBC: nrgba.Pix is indexed (Go: pix)
				tr, tg, tb := d.transparent[1], d.transparent[3], d.transparent[5]
				for x := 0; x < width; x++ {
					r := cdat[j+0]
					g := cdat[j+1]
					b := cdat[j+2]
					a := uint8(0xff)
					if r == tr && g == tg && b == tb {
						a = 0x00
					}
					nrgba.Pix[i+0] = r
					nrgba.Pix[i+1] = g
					nrgba.Pix[i+2] = b
					nrgba.Pix[i+3] = a
					i += 4
					j += 3
				}
				pixOffset += nrgba.Stride
			} else {
				i, j := pixOffset, 0 // GBC: rgba.Pix is indexed (Go: pix)
				for x := 0; x < width; x++ {
					rgba.Pix[i+0] = cdat[j+0]
					rgba.Pix[i+1] = cdat[j+1]
					rgba.Pix[i+2] = cdat[j+2]
					rgba.Pix[i+3] = 0xff
					i += 4
					j += 3
				}
				pixOffset += rgba.Stride
			}
		case cbP1:
			for x := 0; x < width; x += 8 {
				b := cdat[x/8]
				for x2 := 0; x2 < 8 && x+x2 < width; x2++ {
					idx := b >> 7
					if len(paletted.Palette) <= int(idx) {
						d.extendPalette(&paletted.Palette, int(idx)+1)
					}
					paletted.SetColorIndex(x+x2, y, idx)
					b <<= 1
				}
			}
		case cbP2:
			for x := 0; x < width; x += 4 {
				b := cdat[x/4]
				for x2 := 0; x2 < 4 && x+x2 < width; x2++ {
					idx := b >> 6
					if len(paletted.Palette) <= int(idx) {
						d.extendPalette(&paletted.Palette, int(idx)+1)
					}
					paletted.SetColorIndex(x+x2, y, idx)
					b <<= 2
				}
			}
		case cbP4:
			for x := 0; x < width; x += 2 {
				b := cdat[x/2]
				for x2 := 0; x2 < 2 && x+x2 < width; x2++ {
					idx := b >> 4
					if len(paletted.Palette) <= int(idx) {
						d.extendPalette(&paletted.Palette, int(idx)+1)
					}
					paletted.SetColorIndex(x+x2, y, idx)
					b <<= 4
				}
			}
		case cbP8:
			if len(paletted.Palette) != 256 {
				for x := 0; x < width; x++ {
					if len(paletted.Palette) <= int(cdat[x]) {
						d.extendPalette(&paletted.Palette, int(cdat[x])+1)
					}
				}
			}
			copy(paletted.Pix[pixOffset:], cdat)
			pixOffset += paletted.Stride
		case cbTCA8:
			copy(nrgba.Pix[pixOffset:], cdat)
			pixOffset += nrgba.Stride
		case cbG16:
			if d.useTransparent {
				ty := uint16(d.transparent[0])<<8 | uint16(d.transparent[1])
				for x := 0; x < width; x++ {
					ycol := uint16(cdat[2*x+0])<<8 | uint16(cdat[2*x+1])
					acol := uint16(0xffff)
					if ycol == ty {
						acol = 0x0000
					}
					nrgba64.SetNRGBA64(x, y, color.NRGBA64{ycol, ycol, ycol, acol})
				}
			} else {
				for x := 0; x < width; x++ {
					ycol := uint16(cdat[2*x+0])<<8 | uint16(cdat[2*x+1])
					gray16.SetGray16(x, y, color.Gray16{ycol})
				}
			}
		case cbGA16:
			for x := 0; x < width; x++ {
				ycol := uint16(cdat[4*x+0])<<8 | uint16(cdat[4*x+1])
				acol := uint16(cdat[4*x+2])<<8 | uint16(cdat[4*x+3])
				nrgba64.SetNRGBA64(x, y, color.NRGBA64{ycol, ycol, ycol, acol})
			}
		case cbTC16:
			if d.useTransparent {
				tr := uint16(d.transparent[0])<<8 | uint16(d.transparent[1])
				tg := uint16(d.transparent[2])<<8 | uint16(d.transparent[3])
				tb := uint16(d.transparent[4])<<8 | uint16(d.transparent[5])
				for x := 0; x < width; x++ {
					rcol := uint16(cdat[6*x+0])<<8 | uint16(cdat[6*x+1])
					gcol := uint16(cdat[6*x+2])<<8 | uint16(cdat[6*x+3])
					bcol := uint16(cdat[6*x+4])<<8 | uint16(cdat[6*x+5])
					acol := uint16(0xffff)
					if rcol == tr && gcol == tg && bcol == tb {
						acol = 0x0000
					}
					nrgba64.SetNRGBA64(x, y, color.NRGBA64{rcol, gcol, bcol, acol})
				}
			} else {
				for x := 0; x < width; x++ {
					rcol := uint16(cdat[6*x+0])<<8 | uint16(cdat[6*x+1])
					gcol := uint16(cdat[6*x+2])<<8 | uint16(cdat[6*x+3])
					bcol := uint16(cdat[6*x+4])<<8 | uint16(cdat[6*x+5])
					rgba64.SetRGBA64(x, y, color.RGBA64{rcol, gcol, bcol, 0xffff})
				}
			}
		case cbTCA16:
			for x := 0; x < width; x++ {
				rcol := uint16(cdat[8*x+0])<<8 | uint16(cdat[8*x+1])
				gcol := uint16(cdat[8*x+2])<<8 | uint16(cdat[8*x+3])
				bcol := uint16(cdat[8*x+4])<<8 | uint16(cdat[8*x+5])
				acol := uint16(cdat[8*x+6])<<8 | uint16(cdat[8*x+7])
				nrgba64.SetNRGBA64(x, y, color.NRGBA64{rcol, gcol, bcol, acol})
			}
		}

		// The current row for y is the previous row for y+1.
		pr, cr = cr, pr
	}

	return pick(gray, rgba, paletted, nrgba, gray16, rgba64, nrgba64), nil
}

// pick returns the image readImagePass made (GBC: Go's img).
func pick(gray *image.Gray, rgba *image.RGBA, paletted *image.Paletted, nrgba *image.NRGBA, gray16 *image.Gray16, rgba64 *image.RGBA64, nrgba64 *image.NRGBA64) image.Image {
	switch {
	case gray != nil:
		return gray
	case rgba != nil:
		return rgba
	case paletted != nil:
		return paletted
	case nrgba != nil:
		return nrgba
	case gray16 != nil:
		return gray16
	case rgba64 != nil:
		return rgba64
	case nrgba64 != nil:
		return nrgba64
	}
	return nil
}

// paletteCopy returns a copy of the first n entries of the palette (GBC:
// Go shares d.palette[:n] with every image).
func (d *decoder) paletteCopy(n int) color.Palette {
	p := make(color.Palette, 0, n)
	for i := 0; i < n; i++ {
		p = append(p, d.palette[i])
	}
	return p
}

// extendPalette extends *p to n entries from the palette (GBC: Go's
// *p = (*p)[:n], which reaches into the backing array of d.palette).
func (d *decoder) extendPalette(p *color.Palette, n int) {
	for i := len(*p); i < n; i++ {
		*p = append(*p, d.palette[i])
	}
}

// mergePassInto merges a single pass into a full sized image.
//
// (GBC: each case merges the pixels of its type, mergePix; Go keeps
// the target's pixel slice in a variable.)
//
//gbc:param dst=mut src=ref
func (d *decoder) mergePassInto(dst image.Image, src image.Image, pass int) {
	p := interlacing[pass]
	bounds := src.Bounds()
	switch target := dst.(type) {
	case *image.Alpha:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.Alpha).Pix, 1, bounds, p)
	case *image.Alpha16:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.Alpha16).Pix, 2, bounds, p)
	case *image.Gray:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.Gray).Pix, 1, bounds, p)
	case *image.Gray16:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.Gray16).Pix, 2, bounds, p)
	case *image.NRGBA:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.NRGBA).Pix, 4, bounds, p)
	case *image.NRGBA64:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.NRGBA64).Pix, 8, bounds, p)
	case *image.Paletted:
		source := src.(*image.Paletted)
		if len(target.Palette) < len(source.Palette) {
			// readImagePass can return a paletted image whose implicit palette
			// length (one more than the maximum Pix value) is larger than the
			// explicit palette length (what's in the PLTE chunk). Make the
			// same adjustment here.
			d.extendPalette(&target.Palette, len(source.Palette))
		}
		mergePix(target.Pix, target.Stride, target.Rect, source.Pix, 1, bounds, p)
	case *image.RGBA:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.RGBA).Pix, 4, bounds, p)
	case *image.RGBA64:
		mergePix(target.Pix, target.Stride, target.Rect, src.(*image.RGBA64).Pix, 8, bounds, p)
	}
}

// mergePix is mergePassInto's loop (GBC).
func mergePix(dstPix []uint8, stride int, rect image.Rectangle, srcPix []uint8, bytesPerPixel int, bounds image.Rectangle, p interlaceScan) {
	s := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		dBase := (y*p.yFactor+p.yOffset-rect.Min.Y)*stride + (p.xOffset-rect.Min.X)*bytesPerPixel
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			d := dBase + x*p.xFactor*bytesPerPixel
			copy(dstPix[d:], srcPix[s:s+bytesPerPixel])
			s += bytesPerPixel
		}
	}
}

func (d *decoder) parseIDAT(length uint32) (err error) {
	d.idatLength = length
	d.img, err = d.decode()
	if err != nil {
		return err
	}
	return d.verifyChecksum()
}

func (d *decoder) parseIEND(length uint32) error {
	if length != 0 {
		return FormatError("bad IEND length")
	}
	return d.verifyChecksum()
}

func (d *decoder) parseChunk(configOnly bool) error {
	// Read the length and chunk type.
	if _, err := io.ReadFull(d.r, d.tmp[:8]); err != nil {
		return err
	}
	length := binary.BigEndian.Uint32(d.tmp[:4])
	d.crc = crc32.Update(0, crc32.IEEETable, d.tmp[4:8])

	// Read the chunk data.
	switch string(d.tmp[4:8]) {
	case "IHDR":
		if d.stage != dsStart {
			return chunkOrderError
		}
		d.stage = dsSeenIHDR
		return d.parseIHDR(length)
	case "PLTE":
		if d.stage != dsSeenIHDR {
			return chunkOrderError
		}
		d.stage = dsSeenPLTE
		return d.parsePLTE(length)
	case "tRNS":
		if cbPaletted(d.cb) {
			if d.stage != dsSeenPLTE {
				return chunkOrderError
			}
		} else if cbTrueColor(d.cb) {
			if d.stage != dsSeenIHDR && d.stage != dsSeenPLTE {
				return chunkOrderError
			}
		} else if d.stage != dsSeenIHDR {
			return chunkOrderError
		}
		d.stage = dsSeentRNS
		return d.parsetRNS(length)
	case "IDAT":
		if d.stage < dsSeenIHDR || d.stage > dsSeenIDAT || (d.stage == dsSeenIHDR && cbPaletted(d.cb)) {
			return chunkOrderError
		} else if d.stage == dsSeenIDAT {
			// Ignore trailing zero-length or garbage IDAT chunks.
			//
			// This does not affect valid PNG images that contain multiple IDAT
			// chunks, since the first call to parseIDAT below will consume all
			// consecutive IDAT chunks required for decoding the image.
			break
		}
		d.stage = dsSeenIDAT
		if configOnly {
			return nil
		}
		return d.parseIDAT(length)
	case "IEND":
		if d.stage != dsSeenIDAT {
			return chunkOrderError
		}
		d.stage = dsSeenIEND
		return d.parseIEND(length)
	}
	if length > 0x7fffffff {
		return FormatError(fmt.Sprintf("Bad chunk length: %d", length))
	}
	// Ignore this chunk (of a known length).
	var ignored [4096]byte
	for length > 0 {
		n, err := io.ReadFull(d.r, ignored[:min(len(ignored), int(length))])
		if err != nil {
			return err
		}
		d.crc = crc32.Update(d.crc, crc32.IEEETable, ignored[:n])
		length -= uint32(n)
	}
	return d.verifyChecksum()
}

func (d *decoder) verifyChecksum() error {
	return verifyChecksum(d.r, d.crc, d.tmp[:4])
}

// verifyChecksum reads a chunk's CRC from r and compares it with crc
// (GBC: shared by the decoder and the idatReader).
//
//gbc:param r=ref
func verifyChecksum(r io.Reader, crc uint32, tmp []byte) error {
	if _, err := io.ReadFull(r, tmp[:4]); err != nil {
		return err
	}
	if binary.BigEndian.Uint32(tmp[:4]) != crc {
		return FormatError("invalid checksum")
	}
	return nil
}

func (d *decoder) checkHeader() error {
	_, err := io.ReadFull(d.r, d.tmp[:len(pngHeader)])
	if err != nil {
		return err
	}
	if string(d.tmp[:len(pngHeader)]) != pngHeader {
		return FormatError("not a PNG file")
	}
	return nil
}

// Decode reads a PNG image from r and returns it as an [image.Image].
// The type of Image returned depends on the PNG contents.
//
//gbc:param r=ref
func Decode(r io.Reader) (image.Image, error) {
	d := newDecoder(r)
	if err := d.checkHeader(); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	for d.stage != dsSeenIEND {
		if err := d.parseChunk(false); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
	}
	return d.img, nil
}

// DecodeConfig returns the color model and dimensions of a PNG image without
// decoding the entire image.
//
//gbc:param r=ref
func DecodeConfig(r io.Reader) (image.Config, error) {
	d := newDecoder(r)
	if err := d.checkHeader(); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return image.Config{}, err
	}

	for {
		if err := d.parseChunk(true); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return image.Config{}, err
		}

		if cbPaletted(d.cb) {
			if d.stage >= dsSeentRNS {
				break
			}
		} else {
			if d.stage >= dsSeenIHDR {
				break
			}
		}
	}

	var cm color.Model
	switch d.cb {
	case cbG1, cbG2, cbG4, cbG8:
		cm = color.GrayModel
	case cbGA8:
		cm = color.NRGBAModel
	case cbTC8:
		cm = color.RGBAModel
	case cbP1, cbP2, cbP4, cbP8:
		cm = d.paletteCopy(d.npal)
	case cbTCA8:
		cm = color.NRGBAModel
	case cbG16:
		cm = color.Gray16Model
	case cbGA16:
		cm = color.NRGBA64Model
	case cbTC16:
		cm = color.RGBA64Model
	case cbTCA16:
		cm = color.NRGBA64Model
	}
	return image.Config{
		ColorModel: cm,
		Width:      d.width,
		Height:     d.height,
	}, nil
}

// newDecoder returns a decoder reading r (GBC: Go's &decoder{...}).
func newDecoder(r io.Reader) *decoder {
	return &decoder{r: r}
}

// GBC: init registers the png codec (register_gbc.go).
