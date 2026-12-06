// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zip

import (
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/internal/flatecore"
	"hash"
	"hash/crc32"
	"io"
	"strings"
	"unicode/utf8"
)

// GBC: Go's Writer is writeState here, its methods given the output
// stream (out); the Writer (writer_gbc.go) borrows the stream and keeps
// the state behind a mutex. Go's per-entry fileWriter is the state's
// current entry, written through the Writer (an io.Writer cannot borrow
// the Writer in GBC); Go's bufio.Writer over the stream is countWriter's
// buffer, with bufio's semantics.

var (
	errLongName  = errors.New("zip: FileHeader.Name too long")
	errLongExtra = errors.New("zip: FileHeader.Extra too long")
)

// writeState is Go's Writer without its stream.
type writeState struct {
	cw      countWriter
	dir     []*header
	cur     entry // Go's last fileWriter (and the writer Create returned)
	closed  bool
	comment string
}

type header struct {
	FileHeader // (GBC: a copy of the caller's FileHeader)
	offset     uint64
	raw        bool
}

// The kinds of the current entry: the writer CreateHeader or CreateRaw
// returned in Go.
const (
	entryNone = iota // none yet, or the Writer is closed
	entryDir         // Go's dirWriter
	entryFile        // Go's fileWriter
)

// entry is Go's fileWriter (and dirWriter), the header being w.dir's
// last.
type entry struct {
	kind      int
	raw       bool
	deflate   bool                 // Deflate (Go: the compressor of the method)
	comp      flatecore.Compressor // when deflate
	rawCount  int64                // bytes written to the compressor
	compCount int64                // bytes the compressor wrote
	crc32     hash.Hash32
	closed    bool
}

// SetOffset sets the offset of the beginning of the zip data within the
// underlying writer. It should be used when the zip data is appended to an
// existing file, such as a binary executable.
// It must be called before any data is written.
func (w *writeState) SetOffset(n int64) {
	if w.cw.count != 0 {
		panic("zip: SetOffset called after data was written")
	}
	w.cw.count = n
}

// flush is Go's Writer.Flush.
//
//gbc:param out=ref
func (w *writeState) flush(out io.Writer) error {
	return w.cw.Flush(out)
}

// SetComment sets the end-of-central-directory comment field.
// It can only be called before [Writer.Close].
func (w *writeState) SetComment(comment string) error {
	if len(comment) > uint16max {
		return errors.New("zip: Writer.Comment too long")
	}
	w.comment = comment
	return nil
}

// close is Go's Writer.Close.
//
//gbc:param out=ref
func (w *writeState) close(out io.Writer) error {
	if w.cur.kind == entryFile && !w.cur.closed {
		if err := w.closeEntry(out); err != nil {
			return err
		}
	}
	w.cur.kind = entryNone // Go: w.last = nil
	if w.closed {
		return errors.New("zip: writer closed twice")
	}
	w.closed = true

	// write central directory
	start := w.cw.count
	for _, h := range w.dir {
		b := writeBuf{b: make([]byte, directoryHeaderLen)}
		b.uint32(uint32(directoryHeaderSignature))
		b.uint16(h.CreatorVersion)
		b.uint16(h.ReaderVersion)
		b.uint16(h.Flags)
		b.uint16(h.Method)
		b.uint16(h.ModifiedTime)
		b.uint16(h.ModifiedDate)
		b.uint32(h.CRC32)
		if h.isZip64() || h.offset >= uint32max {
			// the file needs a zip64 header. store maxint in both
			// 32 bit size fields (and offset later) to signal that the
			// zip64 extra header should be used.
			b.uint32(uint32max) // compressed size
			b.uint32(uint32max) // uncompressed size

			// append a zip64 extra block to Extra
			eb := writeBuf{b: make([]byte, 28)}
			eb.uint16(zip64ExtraID)
			eb.uint16(24) // size = 3x uint64
			eb.uint64(h.UncompressedSize64)
			eb.uint64(h.CompressedSize64)
			eb.uint64(h.offset)
			h.Extra = append(h.Extra, eb.b...)
		} else {
			b.uint32(h.CompressedSize)
			b.uint32(h.UncompressedSize)
		}

		b.uint16(uint16(len(h.Name)))
		b.uint16(uint16(len(h.Extra)))
		b.uint16(uint16(len(h.Comment)))
		b.skip(4) // skip disk number start and internal file attr (2x uint16)
		b.uint32(h.ExternalAttrs)
		if h.offset > uint32max {
			b.uint32(uint32max)
		} else {
			b.uint32(uint32(h.offset))
		}
		if _, err := w.cw.Write(out, b.b); err != nil {
			return err
		}
		if _, err := w.cw.Write(out, []byte(h.Name)); err != nil {
			return err
		}
		if _, err := w.cw.Write(out, h.Extra); err != nil {
			return err
		}
		if _, err := w.cw.Write(out, []byte(h.Comment)); err != nil {
			return err
		}
	}
	end := w.cw.count

	records := uint64(len(w.dir))
	size := uint64(end - start)
	offset := uint64(start)

	if records >= uint16max || size >= uint32max || offset >= uint32max {
		b := writeBuf{b: make([]byte, directory64EndLen+directory64LocLen)}

		// zip64 end of central directory record
		b.uint32(directory64EndSignature)
		b.uint64(directory64EndLen - 12) // length minus signature (uint32) and length fields (uint64)
		b.uint16(zipVersion45)           // version made by
		b.uint16(zipVersion45)           // version needed to extract
		b.uint32(0)                      // number of this disk
		b.uint32(0)                      // number of the disk with the start of the central directory
		b.uint64(records)                // total number of entries in the central directory on this disk
		b.uint64(records)                // total number of entries in the central directory
		b.uint64(size)                   // size of the central directory
		b.uint64(offset)                 // offset of start of central directory with respect to the starting disk number

		// zip64 end of central directory locator
		b.uint32(directory64LocSignature)
		b.uint32(0)           // number of the disk with the start of the zip64 end of central directory
		b.uint64(uint64(end)) // relative offset of the zip64 end of central directory record
		b.uint32(1)           // total number of disks

		if _, err := w.cw.Write(out, b.b); err != nil {
			return err
		}

		// store max values in the regular end record to signal
		// that the zip64 values should be used instead
		records = uint16max
		size = uint32max
		offset = uint32max
	}

	// write end record
	b := writeBuf{b: make([]byte, directoryEndLen)}
	b.uint32(uint32(directoryEndSignature))
	b.skip(4)                        // skip over disk number and first disk number (2x uint16)
	b.uint16(uint16(records))        // number of entries this disk
	b.uint16(uint16(records))        // number of entries total
	b.uint32(uint32(size))           // size of directory
	b.uint32(uint32(offset))         // start of directory
	b.uint16(uint16(len(w.comment))) // byte size of EOCD comment
	if _, err := w.cw.Write(out, b.b); err != nil {
		return err
	}
	if _, err := w.cw.Write(out, []byte(w.comment)); err != nil {
		return err
	}

	return w.cw.Flush(out)
}

// detectUTF8 reports whether s is a valid UTF-8 string, and whether the string
// must be considered UTF-8 encoding (i.e., not compatible with CP-437, ASCII,
// or any other common encoding).
func detectUTF8(s string) (valid, require bool) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		// Officially, ZIP uses CP-437, but many readers use the system's
		// local character encoding. Most encoding are compatible with a large
		// subset of CP-437, which itself is ASCII-like.
		//
		// Forbid 0x7e and 0x5c since EUC-KR and Shift-JIS replace those
		// characters with localized currency and overline characters.
		if r < 0x20 || r > 0x7d || r == 0x5c {
			if !utf8.ValidRune(r) || (r == utf8.RuneError && size == 1) {
				return false, false
			}
			require = true
		}
	}
	return true, require
}

// prepare performs the bookkeeping operations required at the start of
// CreateHeader and CreateRaw (GBC: without Go's check for the previous
// call's FileHeader, which is copied here).
//
//gbc:param out=ref
func (w *writeState) prepare(out io.Writer) error {
	if w.cur.kind == entryFile && !w.cur.closed {
		if err := w.closeEntry(out); err != nil {
			return err
		}
	}
	return nil
}

// createHeader is Go's Writer.CreateHeader, on a copy of fh.
//
//gbc:param out=ref fh=ref
func (w *writeState) createHeader(out io.Writer, fh *FileHeader) error {
	if err := w.prepare(out); err != nil {
		return err
	}
	h := &header{
		FileHeader: fh.clone(),
		offset:     uint64(w.cw.count),
	}

	// The ZIP format has a sad state of affairs regarding character encoding.
	// Officially, the name and comment fields are supposed to be encoded
	// in CP-437 (which is mostly compatible with ASCII), unless the UTF-8
	// flag bit is set. However, there are several problems:
	//
	//	* Many ZIP readers still do not support UTF-8.
	//	* If the UTF-8 flag is cleared, several readers simply interpret the
	//	name and comment fields as whatever the local system encoding is.
	//
	// In order to avoid breaking readers without UTF-8 support,
	// we avoid setting the UTF-8 flag if the strings are CP-437 compatible.
	// However, if the strings require multibyte UTF-8 encoding and is a
	// valid UTF-8 string, then we set the UTF-8 bit.
	//
	// For the case, where the user explicitly wants to specify the encoding
	// as UTF-8, they will need to set the flag bit themselves.
	utf8Valid1, utf8Require1 := detectUTF8(h.Name)
	utf8Valid2, utf8Require2 := detectUTF8(h.Comment)
	switch {
	case h.NonUTF8:
		h.Flags &^= 0x800
	case (utf8Require1 || utf8Require2) && (utf8Valid1 && utf8Valid2):
		h.Flags |= 0x800
	}

	h.CreatorVersion = h.CreatorVersion&0xff00 | zipVersion20 // preserve compatibility byte
	h.ReaderVersion = zipVersion20

	// If Modified is set, this takes precedence over MS-DOS timestamp fields.
	if !h.Modified.IsZero() {
		// Contrary to the FileHeader.SetModTime method, we intentionally
		// do not convert to UTC, because we assume the user intends to encode
		// the date using the specified timezone. A user may want this control
		// because many legacy ZIP readers interpret the timestamp according
		// to the local timezone.
		//
		// The timezone is only non-UTC if a user directly sets the Modified
		// field directly themselves. All other approaches sets UTC.
		h.ModifiedDate, h.ModifiedTime = timeToMsDosTime(h.Modified)

		// Use "extended timestamp" format since this is what Info-ZIP uses.
		// Nearly every major ZIP implementation uses a different format,
		// but at least most seem to be able to understand the other formats.
		//
		// This format happens to be identical for both local and central header
		// if modification time is the only timestamp being encoded.
		mt := uint32(h.Modified.Unix())
		eb := writeBuf{b: make([]byte, 9)} // 2*SizeOf(uint16) + SizeOf(uint8) + SizeOf(uint32)
		eb.uint16(extTimeExtraID)
		eb.uint16(5)  // Size: SizeOf(uint8) + SizeOf(uint32)
		eb.uint8(1)   // Flags: ModTime
		eb.uint32(mt) // ModTime
		h.Extra = append(h.Extra, eb.b...)
	}

	var cur entry
	if strings.HasSuffix(h.Name, "/") {
		// Set the compression method to Store to ensure data length is truly zero,
		// which the writeHeader method always encodes for the size fields.
		// This is necessary as most compression formats have non-zero lengths
		// even when compressing an empty string.
		h.Method = Store
		h.Flags &^= 0x8 // we will not write a data descriptor

		// Explicitly clear sizes as they have no meaning for directories.
		h.CompressedSize = 0
		h.CompressedSize64 = 0
		h.UncompressedSize = 0
		h.UncompressedSize64 = 0

		cur.kind = entryDir
	} else {
		h.Flags |= 0x8 // we will write a data descriptor

		cur.kind = entryFile
		cur.crc32 = crc32.NewIEEE()
		switch h.Method {
		case Store:
		case Deflate:
			cur.deflate = true
			var none []byte
			cur.comp.Init(5, none[:], false) // Go's newFlateWriter: level 5
		default:
			return ErrAlgorithm
		}
	}
	err := writeHeader(&w.cw, out, h)
	w.dir = append(w.dir, h) // (GBC: after writing it, as dir owns it)
	if err != nil {
		return err
	}
	w.cur = cur // Go: w.last = fw (nil for a directory)
	return nil
}

//gbc:param cw=mut out=ref h=ref
func writeHeader(cw *countWriter, out io.Writer, h *header) error {
	const maxUint16 = 1<<16 - 1
	if len(h.Name) > maxUint16 {
		return errLongName
	}
	if len(h.Extra) > maxUint16 {
		return errLongExtra
	}

	b := writeBuf{b: make([]byte, fileHeaderLen)}
	b.uint32(uint32(fileHeaderSignature))
	b.uint16(h.ReaderVersion)
	b.uint16(h.Flags)
	b.uint16(h.Method)
	b.uint16(h.ModifiedTime)
	b.uint16(h.ModifiedDate)
	// In raw mode (caller does the compression), the values are either
	// written here or in the trailing data descriptor based on the header
	// flags.
	if h.raw && !h.hasDataDescriptor() {
		b.uint32(h.CRC32)
		b.uint32(uint32(min(h.CompressedSize64, uint32max)))
		b.uint32(uint32(min(h.UncompressedSize64, uint32max)))
	} else {
		// When this package handle the compression, these values are
		// always written to the trailing data descriptor.
		b.uint32(0) // crc32
		b.uint32(0) // compressed size
		b.uint32(0) // uncompressed size
	}
	b.uint16(uint16(len(h.Name)))
	b.uint16(uint16(len(h.Extra)))
	if _, err := cw.Write(out, b.b); err != nil {
		return err
	}
	if _, err := cw.Write(out, []byte(h.Name)); err != nil {
		return err
	}
	_, err := cw.Write(out, h.Extra)
	return err
}

// createRaw is Go's Writer.CreateRaw, on a copy of fh.
//
//gbc:param out=ref fh=ref
func (w *writeState) createRaw(out io.Writer, fh *FileHeader) error {
	if err := w.prepare(out); err != nil {
		return err
	}
	h := &header{
		FileHeader: fh.clone(),
		offset:     uint64(w.cw.count),
		raw:        true,
	}
	h.CompressedSize = uint32(min(h.CompressedSize64, uint32max))
	h.UncompressedSize = uint32(min(h.UncompressedSize64, uint32max))

	isDir := strings.HasSuffix(h.Name, "/")
	err := writeHeader(&w.cw, out, h)
	w.dir = append(w.dir, h) // (GBC: after writing it, as dir owns it)
	if err != nil {
		return err
	}

	if isDir {
		w.cur = entry{kind: entryDir} // Go: w.last = nil, a dirWriter returned
		return nil
	}

	w.cur = entry{kind: entryFile, raw: true}
	return nil
}

// write is Go's fileWriter.Write (and dirWriter.Write) on the current
// entry.
//
//gbc:param out=ref p=view
func (w *writeState) write(out io.Writer, p []byte) (int, error) {
	switch w.cur.kind {
	case entryDir:
		if len(p) == 0 {
			return 0, nil
		}
		return 0, errors.New("zip: write to directory")
	case entryNone:
		return 0, errors.New("zip: write to closed file")
	}
	if w.cur.closed {
		return 0, errors.New("zip: write to closed file")
	}
	if w.cur.raw {
		return w.cw.Write(out, p)
	}
	w.cur.crc32.Write(p)
	if !w.cur.deflate {
		n, err := w.cw.Write(out, p)
		w.cur.rawCount += int64(n)
		w.cur.compCount += int64(n)
		return n, err
	}
	n, err := w.cur.comp.Write(p)
	w.cur.rawCount += int64(n)
	if err2 := w.drain(out); err2 != nil && err == nil {
		return n, err2
	}
	return n, err
}

// drain writes the compressor's output (Go's compressor writes it to
// its countWriter as it goes).
//
//gbc:param out=ref
func (w *writeState) drain(out io.Writer) error {
	b := w.cur.comp.Take()
	if len(b) == 0 {
		return nil
	}
	n, err := w.cw.Write(out, b)
	w.cur.compCount += int64(n)
	return err
}

// closeEntry is Go's fileWriter.close.
//
//gbc:param out=ref
func (w *writeState) closeEntry(out io.Writer) error {
	if w.cur.closed {
		return errors.New("zip: file closed twice")
	}
	w.cur.closed = true
	if w.cur.raw {
		return w.writeDataDescriptor(out)
	}
	if w.cur.deflate {
		err := w.cur.comp.Close()
		if err2 := w.drain(out); err == nil {
			err = err2
		}
		if err != nil {
			return err
		}
	}

	// update FileHeader
	fh := &w.dir[len(w.dir)-1].FileHeader
	fh.CRC32 = w.cur.crc32.Sum32()
	fh.CompressedSize64 = uint64(w.cur.compCount)
	fh.UncompressedSize64 = uint64(w.cur.rawCount)

	if fh.isZip64() {
		fh.CompressedSize = uint32max
		fh.UncompressedSize = uint32max
		fh.ReaderVersion = zipVersion45 // requires 4.5 - File uses ZIP64 format extensions
	} else {
		fh.CompressedSize = uint32(fh.CompressedSize64)
		fh.UncompressedSize = uint32(fh.UncompressedSize64)
	}

	return w.writeDataDescriptor(out)
}

//gbc:param out=ref
func (w *writeState) writeDataDescriptor(out io.Writer) error {
	fh := &w.dir[len(w.dir)-1].FileHeader
	if !fh.hasDataDescriptor() {
		return nil
	}
	// Write data descriptor. This is more complicated than one would
	// think, see e.g. comments in zipfile.c:putextended() and
	// https://bugs.openjdk.org/browse/JDK-7073588.
	// The approach here is to write 8 byte sizes if needed without
	// adding a zip64 extra in the local header (too late anyway).
	n := dataDescriptorLen
	if fh.isZip64() {
		n = dataDescriptor64Len
	}
	b := writeBuf{b: make([]byte, n)}
	b.uint32(dataDescriptorSignature) // de-facto standard, required by OS X
	b.uint32(fh.CRC32)
	if fh.isZip64() {
		b.uint64(fh.CompressedSize64)
		b.uint64(fh.UncompressedSize64)
	} else {
		b.uint32(fh.CompressedSize)
		b.uint32(fh.UncompressedSize)
	}
	_, err := w.cw.Write(out, b.b)
	return err
}

// copyFile is Go's Writer.Copy.
//
//gbc:param out=ref f=ref
func (w *writeState) copyFile(out io.Writer, f *File) error {
	if f.bodyErr != nil {
		return dupErr(f.bodyErr)
	}
	if err := w.createRaw(out, &f.FileHeader); err != nil {
		return err
	}
	_, err := w.write(out, f.body)
	return err
}

// countWriter is Go's countWriter over a bufio.Writer of 4096 bytes
// (GBC: the buffer is here, the stream given to each call).
type countWriter struct {
	buf   []byte
	err   error
	count int64
}

const bufSize = 4096

// Write is bufio.Writer.Write, counting what it accepted.
//
//gbc:param out=ref p=view
func (w *countWriter) Write(out io.Writer, p []byte) (int, error) {
	nn := 0
	for len(p) > bufSize-len(w.buf) && w.err == nil {
		var n int
		if len(w.buf) == 0 {
			// Large write, empty buffer.
			// Write directly from p to avoid copy.
			var err error
			n, err = out.Write(p)
			w.err = err
		} else {
			n = bufSize - len(w.buf)
			w.buf = append(w.buf, p[:n]...)
			w.flushBuf(out)
		}
		nn += n
		p = p[n:]
	}
	if w.err != nil {
		w.count += int64(nn)
		return nn, dupErr(w.err)
	}
	w.buf = append(w.buf, p...)
	nn += len(p)
	w.count += int64(nn)
	return nn, nil
}

// Flush is bufio.Writer.Flush.
//
//gbc:param out=ref
func (w *countWriter) Flush(out io.Writer) error {
	w.flushBuf(out)
	return dupErr(w.err)
}

//gbc:param out=ref
func (w *countWriter) flushBuf(out io.Writer) {
	if w.err != nil || len(w.buf) == 0 {
		return
	}
	n, err := out.Write(w.buf)
	if n < len(w.buf) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		if n > 0 && n < len(w.buf) {
			w.buf = append([]byte(nil), w.buf[n:]...)
		}
		w.err = err
		return
	}
	w.buf = w.buf[:0]
}

// writeBuf is Go's writeBuf as a cursor (GBC: a view cannot be
// re-sliced through a pointer).
type writeBuf struct {
	b []byte
	i int
}

func (b *writeBuf) uint8(v uint8) {
	b.b[b.i] = v
	b.i++
}

func (b *writeBuf) uint16(v uint16) {
	binary.LittleEndian.PutUint16(b.b[b.i:], v)
	b.i += 2
}

func (b *writeBuf) uint32(v uint32) {
	binary.LittleEndian.PutUint32(b.b[b.i:], v)
	b.i += 4
}

func (b *writeBuf) uint64(v uint64) {
	binary.LittleEndian.PutUint64(b.b[b.i:], v)
	b.i += 8
}

func (b *writeBuf) skip(n int) { b.i += n }
