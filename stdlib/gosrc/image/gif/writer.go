// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gif

// GBC standard library (M82 T5): Go 1.26.2's encoder. Edits:
//   - The encoder borrows its writer through a sink: Go's bufio.Writer of
//     4096 bytes (Go writes a writer with Flush and WriteByte directly;
//     GBC buffers every writer and, as Go, calls such a writer's Flush at
//     the end), and the error, returned as a copy (dupErr).
//   - The encoder keeps the screen's width and height instead of a copy
//     of the GIF; Encode encodes its one frame without building a GIF
//     (Go's GIF would hold the image or a shallow copy of it), with the
//     frame's bounds moved to the origin passed to writeImageBlock (Go:
//     a shallow copy with dup.Rect moved).
//   - blockWriter's methods are the encoder's (blockSetup,
//     blockWriteByte, blockClose); the LZW encoder is lzw.go's.
//   - A frame uses the global color table when its encoded table matches
//     (Go first compares the palettes' addresses: a frame whose palette
//     is the global one's slice; in GBC every image owns its palette, and
//     the comparison of the encoded tables gives the same result).
//   - An empty Disposal is the same as nil (GBC slices have no nil).

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"io"
	"math/bits"
)

// Graphic control extension fields.
const (
	gcLabel     = 0xF9
	gcBlockSize = 0x04
)

func log2(x int) int {
	if x < 2 {
		return 0
	}
	return bits.Len(uint(x-1)) - 1
}

// writer is a buffered writer.
type writer interface {
	Flush() error
	io.Writer
	WriteByte(c byte) error // GBC: io.ByteWriter
}

// sink buffers the encoder's writer w, which is passed to each call
// (GBC): Go's bufio.Writer of 4096 bytes, and the first error
// encountered during writing. All attempted writes after the first error
// become no-ops.
type sink struct {
	err error
	buf [4096]byte
	n   int
}

// write is Go's e.write: bufio.Writer.Write.
//
//gbc:param w=ref
func (s *sink) write(w io.Writer, p []byte) {
	if s.err != nil {
		return
	}
	for len(p) > len(s.buf)-s.n && s.err == nil {
		var n int
		if s.n == 0 {
			// Large write, empty buffer: write directly to w.
			n, s.err = w.Write(p)
		} else {
			n = copy(s.buf[s.n:], p)
			s.n += n
			s.flushBuf(w)
		}
		p = p[n:]
	}
	if s.err != nil {
		return
	}
	n := copy(s.buf[s.n:], p)
	s.n += n
}

// writeByte is Go's e.writeByte: bufio.Writer.WriteByte.
//
//gbc:param w=ref
func (s *sink) writeByte(w io.Writer, b byte) {
	if s.err != nil {
		return
	}
	if len(s.buf)-s.n <= 0 {
		s.flushBuf(w)
		if s.err != nil {
			return
		}
	}
	s.buf[s.n] = b
	s.n++
}

// writeString is Go's io.WriteString(e.w, str).
//
//gbc:param w=ref
func (s *sink) writeString(w io.Writer, str string) {
	s.write(w, []byte(str))
}

// flush is Go's e.flush: bufio.Writer.Flush, then the writer's own
// Flush when it is a buffered writer (Go: e.w is that writer).
//
//gbc:param w=ref
func (s *sink) flush(w io.Writer) {
	if s.err != nil {
		return
	}
	s.flushBuf(w)
	if s.err != nil {
		return
	}
	if ww, ok := w.(writer); ok {
		s.err = ww.Flush()
	}
}

// flushBuf writes the buffered bytes (bufio.Writer.Flush).
//
//gbc:param w=ref
func (s *sink) flushBuf(w io.Writer) {
	if s.err != nil || s.n == 0 {
		return
	}
	n, err := w.Write(s.buf[0:s.n])
	if n < s.n && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		if n > 0 && n < s.n {
			for i := 0; i < s.n-n; i++ {
				s.buf[i] = s.buf[n+i]
			}
		}
		s.n -= n
		s.err = err
		return
	}
	s.n = 0
}

// errCopy returns the error again (dupErr).
func (s *sink) errCopy() error {
	//gbc:take
	err, keep := dupErr(s.err)
	s.err = keep
	return err
}

// encoder encodes an image to the GIF format.
//
//gbc:borrows
type encoder struct {
	// w is the writer to write to, through s, which keeps the first
	// error (GBC: Go's w and err).
	w io.Writer
	s sink
	// width and height are the screen's (GBC: Go keeps a copy of the
	// GIF in g).
	width, height int
	// globalCT is the size in bytes of the global color table.
	globalCT int
	// buf is a scratch buffer. It must be at least 256 for the blockWriter.
	buf              [256]byte
	globalColorTable [3 * 256]byte
	localColorTable  [3 * 256]byte
}

// blockWriter writes the block structure of GIF image data, which
// comprises (n, (n bytes)) blocks, with 1 <= n <= 255. It is the
// writer given to the LZW encoder, which is thus immune to the
// blocking. (GBC: the encoder's blockSetup, blockWriteByte and
// blockClose.)

func (e *encoder) blockSetup() {
	e.buf[0] = 0
}

// blockWriteByte is blockWriter.WriteByte.
func (e *encoder) blockWriteByte(c byte) error {
	if e.s.err != nil {
		return e.s.errCopy()
	}

	// Append c to buffered sub-block.
	e.buf[0]++
	e.buf[e.buf[0]] = c
	if e.buf[0] < 255 {
		return nil
	}

	// Flush block
	e.s.write(e.w, e.buf[:256])
	e.buf[0] = 0
	return e.s.errCopy()
}

// blockClose flushes all buffered data to the encoder's writer
// (blockWriter.close).
func (e *encoder) blockClose() {
	// Write the block terminator (0x00), either by itself, or along with a
	// pending sub-block.
	if e.buf[0] == 0 {
		e.s.writeByte(e.w, 0)
	} else {
		n := uint(e.buf[0])
		e.buf[n+1] = 0
		e.s.write(e.w, e.buf[:n+2])
	}
	e.s.flush(e.w)
}

// writeHeader writes the header with the global color table p (empty
// when there is none; Go: e.g.Config.ColorModel), the background index,
// the number of frames and the loop count.
func (e *encoder) writeHeader(p color.Palette, backgroundIndex byte, frames, loopCount int) {
	if e.s.err != nil {
		return
	}
	e.s.writeString(e.w, "GIF89a")
	if e.s.err != nil {
		return
	}

	// Logical screen width and height.
	binary.LittleEndian.PutUint16(e.buf[0:2], uint16(e.width))
	binary.LittleEndian.PutUint16(e.buf[2:4], uint16(e.height))
	e.s.write(e.w, e.buf[:4])

	if len(p) > 0 {
		paddedSize := log2(len(p)) // Size of Global Color Table: 2^(1+n).
		e.buf[0] = fColorTable | uint8(paddedSize)
		e.buf[1] = backgroundIndex
		e.buf[2] = 0x00 // Pixel Aspect Ratio.
		e.s.write(e.w, e.buf[:3])
		var err error
		e.globalCT, err = encodeColorTable(e.globalColorTable[:], p, paddedSize)
		if err != nil && e.s.err == nil {
			e.s.err = err
			return
		}
		e.s.write(e.w, e.globalColorTable[:e.globalCT])
	} else {
		// All frames have a local color table, so a global color table
		// is not needed.
		e.buf[0] = 0x00
		e.buf[1] = 0x00 // Background Color Index.
		e.buf[2] = 0x00 // Pixel Aspect Ratio.
		e.s.write(e.w, e.buf[:3])
	}

	// Add animation info if necessary.
	if frames > 1 && loopCount >= 0 {
		e.buf[0] = 0x21 // Extension Introducer.
		e.buf[1] = 0xff // Application Label.
		e.buf[2] = 0x0b // Block Size.
		e.s.write(e.w, e.buf[:3])
		e.s.writeString(e.w, "NETSCAPE2.0") // Application Identifier.
		if e.s.err != nil {
			return
		}
		e.buf[0] = 0x03 // Block Size.
		e.buf[1] = 0x01 // Sub-block Index.
		binary.LittleEndian.PutUint16(e.buf[2:4], uint16(loopCount))
		e.buf[4] = 0x00 // Block Terminator.
		e.s.write(e.w, e.buf[:5])
	}
}

func encodeColorTable(dst []byte, p color.Palette, size int) (int, error) {
	if uint(size) >= 8 {
		return 0, errors.New("gif: cannot encode color table with more than 256 entries")
	}
	for i, c := range p {
		if c == nil {
			return 0, errors.New("gif: cannot encode color table with nil entries")
		}
		var r, g, b uint8
		// It is most likely that the palette is full of color.RGBAs, so they
		// get a fast path.
		if rgba, ok := c.(color.RGBA); ok {
			r, g, b = rgba.R, rgba.G, rgba.B
		} else {
			rr, gg, bb, _ := c.RGBA()
			r, g, b = uint8(rr>>8), uint8(gg>>8), uint8(bb>>8)
		}
		dst[3*i+0] = r
		dst[3*i+1] = g
		dst[3*i+2] = b
	}
	n := 1 << (size + 1)
	if n > len(p) {
		// Pad with black.
		clear(dst[3*len(p) : 3*n])
	}
	return 3 * n, nil
}

func (e *encoder) colorTablesMatch(localLen, transparentIndex int) bool {
	localSize := 3 * localLen
	if transparentIndex >= 0 {
		trOff := 3 * transparentIndex
		return bytes.Equal(e.globalColorTable[:trOff], e.localColorTable[:trOff]) &&
			bytes.Equal(e.globalColorTable[trOff+3:localSize], e.localColorTable[trOff+3:localSize])
	}
	return bytes.Equal(e.globalColorTable[:localSize], e.localColorTable[:localSize])
}

// writeImageBlock writes frame pm with bounds b (GBC: Go's pm.Bounds(),
// which Encode moves to the origin in a shallow copy).
func (e *encoder) writeImageBlock(pm *image.Paletted, b image.Rectangle, delay int, disposal byte) {
	if e.s.err != nil {
		return
	}

	if len(pm.Palette) == 0 {
		e.s.err = errors.New("gif: cannot encode image block with empty palette")
		return
	}

	if b.Min.X < 0 || b.Max.X >= 1<<16 || b.Min.Y < 0 || b.Max.Y >= 1<<16 {
		e.s.err = errors.New("gif: image block is too large to encode")
		return
	}
	if !b.In(image.Rectangle{Max: image.Point{e.width, e.height}}) {
		e.s.err = errors.New("gif: image block is out of bounds")
		return
	}

	transparentIndex := -1
	for i, c := range pm.Palette {
		if c == nil {
			e.s.err = errors.New("gif: cannot encode color table with nil entries")
			return
		}
		if _, _, _, a := c.RGBA(); a == 0 {
			transparentIndex = i
			break
		}
	}

	if delay > 0 || disposal != 0 || transparentIndex != -1 {
		e.buf[0] = sExtension  // Extension Introducer.
		e.buf[1] = gcLabel     // Graphic Control Label.
		e.buf[2] = gcBlockSize // Block Size.
		if transparentIndex != -1 {
			e.buf[3] = 0x01 | disposal<<2
		} else {
			e.buf[3] = 0x00 | disposal<<2
		}
		binary.LittleEndian.PutUint16(e.buf[4:6], uint16(delay)) // Delay Time (1/100ths of a second)

		// Transparent color index.
		if transparentIndex != -1 {
			e.buf[6] = uint8(transparentIndex)
		} else {
			e.buf[6] = 0x00
		}
		e.buf[7] = 0x00 // Block Terminator.
		e.s.write(e.w, e.buf[:8])
	}
	e.buf[0] = sImageDescriptor
	binary.LittleEndian.PutUint16(e.buf[1:3], uint16(b.Min.X))
	binary.LittleEndian.PutUint16(e.buf[3:5], uint16(b.Min.Y))
	binary.LittleEndian.PutUint16(e.buf[5:7], uint16(b.Dx()))
	binary.LittleEndian.PutUint16(e.buf[7:9], uint16(b.Dy()))
	e.s.write(e.w, e.buf[:9])

	// To determine whether or not this frame's palette is the same as the
	// global palette, we can check a couple things. First, do they actually
	// point to the same []color.Color? If so, they are equal so long as the
	// frame's palette is not longer than the global palette...
	// (GBC: every image owns its palette; the comparison of the encoded
	// tables below gives the same result.)
	paddedSize := log2(len(pm.Palette)) // Size of Local Color Table: 2^(1+n).
	ct, err := encodeColorTable(e.localColorTable[:], pm.Palette, paddedSize)
	if err != nil {
		if e.s.err == nil {
			e.s.err = err
		}
		return
	}
	// This frame's palette is not the very same slice as the global
	// palette, but it might be a copy, possibly with one value turned
	// into transparency by DecodeAll.
	if ct <= e.globalCT && e.colorTablesMatch(len(pm.Palette), transparentIndex) {
		e.s.writeByte(e.w, 0) // Use the global color table.
	} else {
		// Use a local color table.
		e.s.writeByte(e.w, fColorTable|uint8(paddedSize))
		e.s.write(e.w, e.localColorTable[:ct])
	}

	litWidth := paddedSize + 1
	if litWidth < 2 {
		litWidth = 2
	}
	e.s.writeByte(e.w, uint8(litWidth)) // LZW Minimum Code Size.

	e.blockSetup()
	lzww := newLZWWriter(litWidth)
	dx := b.Dx()
	if dx == pm.Stride {
		// Avoid one Write per row.
		_, werr := lzww.Write(e, pm.Pix[:dx*b.Dy()])
		e.s.err = werr
		if e.s.err != nil {
			lzww.Close(e)
			return
		}
	} else {
		for i, y := 0, b.Min.Y; y < b.Max.Y; i, y = i+pm.Stride, y+1 {
			_, werr := lzww.Write(e, pm.Pix[i:i+dx])
			e.s.err = werr
			if e.s.err != nil {
				lzww.Close(e)
				return
			}
		}
	}
	lzww.Close(e)  // flush to bw
	e.blockClose() // flush to e.w
}

// Options are the encoding parameters.
type Options struct {
	// NumColors is the maximum number of colors used in the image.
	// It ranges from 1 to 256.
	NumColors int

	// Quantizer is used to produce a palette with size NumColors.
	// palette.Plan9 is used in place of a nil Quantizer.
	Quantizer draw.Quantizer

	// Drawer is used to convert the source image to the desired palette.
	// draw.FloydSteinberg is used in place of a nil Drawer.
	Drawer draw.Drawer
}

// EncodeAll writes the images in g to w in GIF format with the
// given loop count and delay between frames.
//
//gbc:param w=ref g=ref
func EncodeAll(w io.Writer, g *GIF) error {
	if len(g.Image) == 0 {
		return errors.New("gif: must provide at least one image")
	}

	if len(g.Image) != len(g.Delay) {
		return errors.New("gif: mismatched image and delay lengths")
	}

	// GBC: an empty Disposal is the same as nil.
	if len(g.Disposal) != 0 && len(g.Image) != len(g.Disposal) {
		return errors.New("gif: mismatched image and disposal lengths")
	}
	width, height := g.Config.Width, g.Config.Height
	if g.Config.ColorModel == nil && width == 0 && height == 0 { // Go: e.g.Config == (image.Config{})
		p := g.Image[0].Bounds().Max
		width = p.X
		height = p.Y
	} else if g.Config.ColorModel != nil {
		if _, ok := g.Config.ColorModel.(color.Palette); !ok {
			return errors.New("gif: GIF color model must be a color.Palette")
		}
	}

	e := newEncoder(w, width, height)
	if p, ok := g.Config.ColorModel.(color.Palette); ok {
		e.writeHeader(p, g.BackgroundIndex, len(g.Image), g.LoopCount)
	} else {
		e.writeHeader(nil, g.BackgroundIndex, len(g.Image), g.LoopCount)
	}
	for i, pm := range g.Image {
		disposal := uint8(0)
		if len(g.Disposal) != 0 {
			disposal = g.Disposal[i]
		}
		e.writeImageBlock(pm, pm.Bounds(), g.Delay[i], disposal)
	}
	e.s.writeByte(e.w, sTrailer)
	e.s.flush(e.w)
	return e.s.errCopy()
}

// Encode writes the Image m to w in GIF format.
//
//gbc:param w=ref m=ref
func Encode(w io.Writer, m image.Image, o *Options) error {
	// Check for bounds and size restrictions.
	b := m.Bounds()
	if b.Dx() >= 1<<16 || b.Dy() >= 1<<16 {
		return errors.New("gif: image is too large to encode")
	}

	numColors := 256
	if o != nil && 1 <= o.NumColors && o.NumColors <= 256 {
		numColors = o.NumColors
	}

	// GBC: m itself when it is a Paletted image with at most numColors
	// colors, else a new image (Go: pm).
	if pm, ok := m.(*image.Paletted); ok && len(pm.Palette) <= numColors {
		return encodeOne(w, pm, b)
	}
	var pm *image.Paletted
	if _, ok := m.(*image.Paletted); !ok {
		if cp, ok := m.ColorModel().(color.Palette); ok {
			pm = image.NewPaletted(b, append(color.Palette(nil), cp...))
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					pm.Set(x, y, cp.Convert(m.At(x, y)))
				}
			}
		}
	}
	if pm == nil || len(pm.Palette) > numColors {
		// Set pm to be a palettedized copy of m, including its bounds, which
		// might not start at (0, 0).
		//
		// TODO: Pick a better sub-sample of the Plan 9 palette.
		//gbc:clone
		pm = image.NewPaletted(b, palette.Plan9[:numColors])
		if o != nil && o.Quantizer != nil {
			pm.Palette = o.Quantizer.Quantize(make(color.Palette, 0, numColors), m)
		}
		if o != nil && o.Drawer != nil {
			o.Drawer.Draw(pm, b, m, b.Min)
		} else {
			draw.FloydSteinberg.Draw(pm, b, m, b.Min)
		}
	}
	return encodeOne(w, pm, b)
}

// encodeOne is Encode's EncodeAll of a GIF of the one frame pm, whose
// bounds are b moved to the origin (GBC).
//
//gbc:param w=ref pm=ref
func encodeOne(w io.Writer, pm *image.Paletted, b image.Rectangle) error {
	e := newEncoder(w, b.Dx(), b.Dy())
	e.writeHeader(pm.Palette, 0, 1, 0)
	e.writeImageBlock(pm, pm.Rect.Sub(pm.Rect.Min), 0, 0)
	e.s.writeByte(e.w, sTrailer)
	e.s.flush(e.w)
	return e.s.errCopy()
}

// newEncoder returns an encoder writing to w a screen of width x height
// (GBC: Go's encoder{g: *g}).
func newEncoder(w io.Writer, width, height int) *encoder {
	return &encoder{w: w, width: width, height: height}
}
