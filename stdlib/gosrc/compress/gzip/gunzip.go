// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gzip implements reading and writing of gzip format compressed files,
// as specified in RFC 1952.
//
// GBC standard library (M71): Go 1.26.2's source, lowered by go run
// ./stdlib/lower. Edits: NewReader and NewWriter return pointers in Go,
// so Reader and Writer borrow their stream (as bufio's types do) and
// are declared in GBC syntax (reader_gbc.go, writer_gbc.go: no Go file
// refers to them, so they have no Go twin); their state (Go's other
// fields, readState and writeState here) is behind a mutex, so Read and
// Write take a shared receiver and the types are io.Reader/io.Writer
// (docs/design/0015-stdlib-io.md, amendment of 2026-12-05). The
// DEFLATE decompressor and compressor are compress/internal/flatecore's
// (flate's own NewReader result owns its stream), over the reader's own
// input buffer (Go's bufio.Reader: one byte per Read when the stream is
// an io.ByteReader, else 4096-byte reads); the compressor's bytes are
// written to the stream after each call (Go's bytes; the number of
// underlying Write calls may differ). Stored errors returned again go
// through dupErr (a GBC error has one owner); fmt.Errorf is a
// concatenation. NewReader and NewWriterLevel return a Reader or Writer
// with their error (Go: nil); the Writer then fails every call.
package gzip

import (
	"compress/flate"
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/compress/internal/flatecore"
	"hash/crc32"
	"io"
	"time"
)

const (
	gzipID1     = 0x1f
	gzipID2     = 0x8b
	gzipDeflate = 8
	flagText    = 1 << 0
	flagHdrCrc  = 1 << 1
	flagExtra   = 1 << 2
	flagName    = 1 << 3
	flagComment = 1 << 4
)

var (
	// ErrChecksum is returned when reading GZIP data that has an invalid checksum.
	ErrChecksum = errors.New("gzip: invalid checksum")
	// ErrHeader is returned when reading GZIP data that has an invalid header.
	ErrHeader = errors.New("gzip: invalid header")
)

// noEOF converts io.EOF to io.ErrUnexpectedEOF.
func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// The gzip file stores a header giving metadata about the compressed file.
// That header is exposed as the fields of the [Writer] and [Reader] structs.
//
// Strings must be UTF-8 encoded and may only contain Unicode code points
// U+0001 through U+00FF, due to limitations of the GZIP file format.
type Header struct {
	Comment string    // comment
	Extra   []byte    // "extra data"
	ModTime time.Time // modification time
	Name    string    // file name
	OS      byte      // operating system type
}

// readState is a Reader's state (Go's Reader fields but the Header and
// the stream, which the Reader borrows and passes to each call).
type readState struct {
	in          flatecore.Input // Go's r: the stream or a bufio.Reader over it
	d           flatecore.Decompressor
	digest      uint32 // CRC-32, IEEE polynomial (section 8)
	size        uint32 // Uncompressed size (section 2.3.1)
	buf         [512]byte
	err         error
	multistream bool
}

// reset is Go's Reader.Reset: it returns the header read and the error.
//
//gbc:param src=ref
func (z *readState) reset(src io.Reader) (Header, error) {
	z.digest, z.size = 0, 0
	z.err = nil
	z.multistream = true
	z.in.Reset(src)
	hdr, err := z.readHeader(src)
	if err != nil {
		ret, keep := dupErr(err)
		z.err = keep
		return hdr, ret
	}
	return hdr, nil
}

// readString reads a NUL-terminated string from z.r.
// It treats the bytes read as being encoded as ISO 8859-1 (Latin-1) and
// will output a string encoded using UTF-8.
// This method always updates z.digest with the data read.
//
//gbc:param src=ref
func (z *readState) readString(src io.Reader) (string, error) {
	needConv := false
	for i := 0; ; i++ {
		if i >= len(z.buf) {
			return "", ErrHeader
		}
		c, err := z.in.ByteFrom(src)
		if err != nil {
			return "", err
		}
		z.buf[i] = c
		if z.buf[i] > 0x7f {
			needConv = true
		}
		if z.buf[i] == 0 {
			// Digest covers the NUL terminator.
			z.digest = crc32.Update(z.digest, crc32.IEEETable, z.buf[:i+1])

			// Strings are ISO 8859-1, Latin-1 (RFC 1952, section 2.3.1).
			if needConv {
				s := make([]rune, 0, i)
				for _, v := range z.buf[:i] {
					s = append(s, rune(v))
				}
				return string(s), nil
			}
			return string(z.buf[:i]), nil
		}
	}
}

// readHeader reads the GZIP header according to section 2.3.1.
// This method does not set z.err.
//
//gbc:param src=ref
func (z *readState) readHeader(src io.Reader) (hdr Header, err error) {
	if _, err = z.in.ReadFull(src, z.buf[:10]); err != nil {
		// RFC 1952, section 2.2, says the following:
		//	A gzip file consists of a series of "members" (compressed data sets).
		//
		// Other than this, the specification does not clarify whether a
		// "series" is defined as "one or more" or "zero or more". To err on the
		// side of caution, Go interprets this to mean "zero or more".
		// Thus, it is okay to return io.EOF here.
		return hdr, err
	}
	if z.buf[0] != gzipID1 || z.buf[1] != gzipID2 || z.buf[2] != gzipDeflate {
		return hdr, ErrHeader
	}
	flg := z.buf[3]
	if t := int64(binary.LittleEndian.Uint32(z.buf[4:8])); t > 0 {
		// Section 2.3.1, the zero value for MTIME means that the
		// modified time is not set.
		hdr.ModTime = time.Unix(t, 0)
	}
	// z.buf[8] is XFL and is currently ignored.
	hdr.OS = z.buf[9]
	z.digest = crc32.ChecksumIEEE(z.buf[:10])

	if flg&flagExtra != 0 {
		if _, err = z.in.ReadFull(src, z.buf[:2]); err != nil {
			return hdr, noEOF(err)
		}
		z.digest = crc32.Update(z.digest, crc32.IEEETable, z.buf[:2])
		data := make([]byte, binary.LittleEndian.Uint16(z.buf[:2]))
		if _, err = z.in.ReadFull(src, data); err != nil {
			return hdr, noEOF(err)
		}
		z.digest = crc32.Update(z.digest, crc32.IEEETable, data)
		hdr.Extra = data
	}

	var s string
	if flg&flagName != 0 {
		if s, err = z.readString(src); err != nil {
			return hdr, noEOF(err)
		}
		hdr.Name = s
	}

	if flg&flagComment != 0 {
		if s, err = z.readString(src); err != nil {
			return hdr, noEOF(err)
		}
		hdr.Comment = s
	}

	if flg&flagHdrCrc != 0 {
		if _, err = z.in.ReadFull(src, z.buf[:2]); err != nil {
			return hdr, noEOF(err)
		}
		digest := binary.LittleEndian.Uint16(z.buf[:2])
		if digest != uint16(z.digest) {
			return hdr, ErrHeader
		}
	}

	z.digest = 0
	// Go: flate.NewReader(z.r), or Reset of the one made before.
	z.d.Reset([]byte{})
	return hdr, nil
}

// read is Go's Reader.Read.
//
//gbc:param src=ref
func (z *readState) read(src io.Reader, p []byte) (n int, err error) {
	if z.err != nil {
		return 0, z.stickyErr()
	}

	for n == 0 {
		var derr error
		n, derr = z.d.Read(&z.in, src, p)
		z.err = convErr(derr)
		z.digest = crc32.Update(z.digest, crc32.IEEETable, p[:n])
		z.size += uint32(n)
		if z.err != io.EOF {
			// In the normal case we return here.
			return n, z.stickyErr()
		}

		// Finished file; check checksum and size.
		if _, err := z.in.ReadFull(src, z.buf[:8]); err != nil {
			z.err = noEOF(err)
			return n, z.stickyErr()
		}
		digest := binary.LittleEndian.Uint32(z.buf[:4])
		size := binary.LittleEndian.Uint32(z.buf[4:8])
		if digest != z.digest || size != z.size {
			z.err = ErrChecksum
			return n, z.stickyErr()
		}
		z.digest, z.size = 0, 0

		// File is ok; check if there is another.
		if !z.multistream {
			return n, io.EOF
		}
		z.err = nil // Remove io.EOF

		if _, z.err = z.readHeader(src); z.err != nil {
			return n, z.stickyErr()
		}
	}

	return n, nil
}

// close is Go's Reader.Close (the decompressor's Close).
func (z *readState) close() error {
	return convErr(z.d.Close())
}

// stickyErr returns z.err again (dupErr).
func (z *readState) stickyErr() error {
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
// returns and the one kept for the next call, as Go returns its stored
// error each time (GBC: an error has one owner). Sentinels and flate's
// error types are returned as themselves; another error (from the
// stream) is returned itself and an error with its message is kept.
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
	case err == ErrChecksum:
		return ErrChecksum, ErrChecksum
	case err == ErrHeader:
		return ErrHeader, ErrHeader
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
