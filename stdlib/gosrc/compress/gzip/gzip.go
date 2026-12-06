// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gzip

import (
	"compress/flate"
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/compress/internal/flatecore"
	"hash/crc32"
	"io"
	"strconv"
	"time"
)

// These constants are copied from the [flate] package, so that code that imports
// [compress/gzip] does not also have to import [compress/flate].
const (
	NoCompression      = flate.NoCompression
	BestSpeed          = flate.BestSpeed
	BestCompression    = flate.BestCompression
	DefaultCompression = flate.DefaultCompression
	HuffmanOnly        = flate.HuffmanOnly
)

// writeState is a Writer's state (Go's Writer fields but the Header and
// the stream, which the Writer borrows and passes to each call).
type writeState struct {
	level       int
	wroteHeader bool
	closed      bool
	buf         [10]byte
	c           flatecore.Compressor // Go's compressor *flate.Writer
	hasComp     bool                 // c was initialized (Go: compressor != nil)
	digest      uint32               // CRC-32, IEEE polynomial (section 8)
	size        uint32               // Uncompressed size (section 2.3.1)
	err         error
}

// init is Go's Writer.init (and NewWriterLevel's level check: an
// invalid level is the Writer's error from then on).
func (z *writeState) init(level int) error {
	z.wroteHeader, z.closed = false, false
	z.buf = [10]byte{}
	z.digest, z.size = 0, 0
	z.err = nil
	if level < HuffmanOnly || level > BestCompression {
		z.level = DefaultCompression
		msg := "gzip: invalid compression level: " + strconv.Itoa(level)
		z.err = errors.New(msg)
		return errors.New(msg)
	}
	z.level = level
	if z.hasComp {
		z.c.Reset()
	}
	return nil
}

// writeBytes writes a length-prefixed byte slice to z.w.
//
//gbc:param w=ref b=view
func (z *writeState) writeBytes(w io.Writer, b []byte) error {
	if len(b) > 0xffff {
		return errors.New("gzip.Write: Extra data is too large")
	}
	binary.LittleEndian.PutUint16(z.buf[:2], uint16(len(b)))
	_, err := w.Write(z.buf[:2])
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// writeString writes a UTF-8 string s in GZIP's format to z.w.
// GZIP (RFC 1952) specifies that strings are NUL-terminated ISO 8859-1 (Latin-1).
//
//gbc:param w=ref s=ref
func (z *writeState) writeString(w io.Writer, s string) (err error) {
	// GZIP stores Latin-1 strings; error if non-Latin-1; convert if non-ASCII.
	needconv := false
	for _, v := range s {
		if v == 0 || v > 0xff {
			return errors.New("gzip.Write: non-Latin-1 header string")
		}
		if v > 0x7f {
			needconv = true
		}
	}
	if needconv {
		b := make([]byte, 0, len(s))
		for _, v := range s {
			b = append(b, byte(v))
		}
		_, err = w.Write(b)
	} else {
		_, err = w.Write([]byte(s))
	}
	if err != nil {
		return err
	}
	// GZIP strings are NUL-terminated.
	z.buf[0] = 0
	_, err = w.Write(z.buf[:1])
	return err
}

// write is Go's Writer.Write.
//
//gbc:param w=ref h=ref p=view
func (z *writeState) write(w io.Writer, h *Header, p []byte) (int, error) {
	if z.err != nil {
		return 0, z.stickyErr()
	}
	var n int
	// Write the GZIP header lazily.
	if !z.wroteHeader {
		z.wroteHeader = true
		z.buf = [10]byte{0: gzipID1, 1: gzipID2, 2: gzipDeflate}
		if h.Extra != nil {
			z.buf[3] |= 0x04
		}
		if h.Name != "" {
			z.buf[3] |= 0x08
		}
		if h.Comment != "" {
			z.buf[3] |= 0x10
		}
		if h.ModTime.After(time.Unix(0, 0)) {
			// Section 2.3.1, the zero value for MTIME means that the
			// modified time is not set.
			binary.LittleEndian.PutUint32(z.buf[4:8], uint32(h.ModTime.Unix()))
		}
		if z.level == BestCompression {
			z.buf[8] = 2
		} else if z.level == BestSpeed {
			z.buf[8] = 4
		}
		z.buf[9] = h.OS
		_, z.err = w.Write(z.buf[:10])
		if z.err != nil {
			return 0, z.stickyErr()
		}
		if h.Extra != nil {
			z.err = z.writeBytes(w, h.Extra)
			if z.err != nil {
				return 0, z.stickyErr()
			}
		}
		if h.Name != "" {
			z.err = z.writeString(w, h.Name)
			if z.err != nil {
				return 0, z.stickyErr()
			}
		}
		if h.Comment != "" {
			z.err = z.writeString(w, h.Comment)
			if z.err != nil {
				return 0, z.stickyErr()
			}
		}
		if !z.hasComp {
			z.c.Init(z.level, []byte{}, false)
			z.hasComp = true
		}
	}
	z.size += uint32(len(p))
	z.digest = crc32.Update(z.digest, crc32.IEEETable, p)
	n, err := z.c.Write(p)
	if derr := z.c.Drain(w); derr != nil {
		n, err = 0, derr
	}
	z.err = err
	return n, z.stickyErr()
}

// flush is Go's Writer.Flush.
//
//gbc:param w=ref h=ref
func (z *writeState) flush(w io.Writer, h *Header) error {
	if z.err != nil {
		return z.stickyErr()
	}
	if z.closed {
		return nil
	}
	if !z.wroteHeader {
		z.write(w, h, []byte{})
		if z.err != nil {
			return z.stickyErr()
		}
	}
	err := z.c.Flush()
	if derr := z.c.Drain(w); derr != nil {
		err = derr
	}
	z.err = err
	return z.stickyErr()
}

// close is Go's Writer.Close.
//
//gbc:param w=ref h=ref
func (z *writeState) close(w io.Writer, h *Header) error {
	if z.err != nil {
		return z.stickyErr()
	}
	if z.closed {
		return nil
	}
	z.closed = true
	if !z.wroteHeader {
		z.write(w, h, []byte{})
		if z.err != nil {
			return z.stickyErr()
		}
	}
	err := z.c.Close()
	if derr := z.c.Drain(w); derr != nil {
		err = derr
	}
	z.err = err
	if z.err != nil {
		return z.stickyErr()
	}
	binary.LittleEndian.PutUint32(z.buf[:4], z.digest)
	binary.LittleEndian.PutUint32(z.buf[4:8], z.size)
	_, z.err = w.Write(z.buf[:8])
	return z.stickyErr()
}

// stickyErr returns z.err again (dupErr).
func (z *writeState) stickyErr() error {
	//gbc:take
	err, keep := dupErr(z.err)
	z.err = keep
	return err
}
