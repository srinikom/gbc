// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zlib

import (
	"compress/flate"
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/compress/internal/flatecore"
	"hash"
	"hash/adler32"
	"io"
	"strconv"
)

// These constants are copied from the [flate] package, so that code that imports
// [compress/zlib] does not also have to import [compress/flate].
const (
	NoCompression      = flate.NoCompression
	BestSpeed          = flate.BestSpeed
	BestCompression    = flate.BestCompression
	DefaultCompression = flate.DefaultCompression
	HuffmanOnly        = flate.HuffmanOnly
)

// writeState is a Writer's state (Go's Writer fields but the stream,
// which the Writer borrows and passes to each call).
type writeState struct {
	level       int
	dict        []byte
	hasDict     bool                 // Go: dict != nil
	c           flatecore.Compressor // Go's compressor *flate.Writer
	hasComp     bool                 // Go: compressor != nil
	digest      hash.Hash32
	err         error
	bad         bool // an invalid level: err from NewWriterLevelDict on
	scratch     [4]byte
	wroteHeader bool
}

// init is NewWriterLevelDict's body (an invalid level is the Writer's
// error from then on).
//
//gbc:param dict=view
func (z *writeState) init(level int, dict []byte) error {
	if level < HuffmanOnly || level > BestCompression {
		msg := "zlib: invalid compression level: " + strconv.Itoa(level)
		z.err = errors.New(msg)
		z.bad = true
		return errors.New(msg)
	}
	z.level = level
	if len(dict) > 0 {
		z.dict = append(z.dict, dict...)
		z.hasDict = true
	}
	return nil
}

// reset is Go's Writer.Reset but for the stream.
func (z *writeState) reset() {
	if z.bad {
		return
	}
	if z.hasComp {
		z.c.Reset()
	}
	if z.digest != nil {
		z.digest.Reset()
	}
	z.err = nil
	z.scratch = [4]byte{}
	z.wroteHeader = false
}

// writeHeader writes the ZLIB header.
//
//gbc:param w=ref
func (z *writeState) writeHeader(w io.Writer) (err error) {
	z.wroteHeader = true
	// ZLIB has a two-byte header (as documented in RFC 1950).
	// The first four bits is the CINFO (compression info), which is 7 for the default deflate window size.
	// The next four bits is the CM (compression method), which is 8 for deflate.
	z.scratch[0] = 0x78
	// The next two bits is the FLEVEL (compression level). The four values are:
	// 0=fastest, 1=fast, 2=default, 3=best.
	// The next bit, FDICT, is set if a dictionary is given.
	// The final five FCHECK bits form a mod-31 checksum.
	switch z.level {
	case -2, 0, 1:
		z.scratch[1] = 0 << 6
	case 2, 3, 4, 5:
		z.scratch[1] = 1 << 6
	case 6, -1:
		z.scratch[1] = 2 << 6
	case 7, 8, 9:
		z.scratch[1] = 3 << 6
	default:
		panic("unreachable")
	}
	if z.hasDict {
		z.scratch[1] |= 1 << 5
	}
	z.scratch[1] += uint8(31 - binary.BigEndian.Uint16(z.scratch[:2])%31)
	if _, err = w.Write(z.scratch[0:2]); err != nil {
		return err
	}
	if z.hasDict {
		// The next four bytes are the Adler-32 checksum of the dictionary.
		binary.BigEndian.PutUint32(z.scratch[:], adler32.Checksum(z.dict))
		if _, err = w.Write(z.scratch[0:4]); err != nil {
			return err
		}
	}
	if !z.hasComp {
		if err = z.c.Init(z.level, z.dict, z.hasDict); err != nil {
			return err
		}
		z.hasComp = true
		z.digest = adler32.New()
	}
	return nil
}

// write is Go's Writer.Write.
//
//gbc:param w=ref p=view
func (z *writeState) write(w io.Writer, p []byte) (n int, err error) {
	if !z.wroteHeader && !z.bad {
		z.err = z.writeHeader(w)
	}
	if z.err != nil {
		return 0, z.stickyErr()
	}
	if len(p) == 0 {
		return 0, nil
	}
	n, err = z.c.Write(p)
	if derr := z.c.Drain(w); derr != nil {
		n, err = 0, derr
	}
	if err != nil {
		z.err = err
		return n, z.stickyErr()
	}
	z.digest.Write(p)
	return n, nil
}

// flush is Go's Writer.Flush.
//
//gbc:param w=ref
func (z *writeState) flush(w io.Writer) error {
	if !z.wroteHeader && !z.bad {
		z.err = z.writeHeader(w)
	}
	if z.err != nil {
		return z.stickyErr()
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
//gbc:param w=ref
func (z *writeState) close(w io.Writer) error {
	if !z.wroteHeader && !z.bad {
		z.err = z.writeHeader(w)
	}
	if z.err != nil {
		return z.stickyErr()
	}
	err := z.c.Close()
	if derr := z.c.Drain(w); derr != nil {
		err = derr
	}
	z.err = err
	if z.err != nil {
		return z.stickyErr()
	}
	checksum := z.digest.Sum32()
	// ZLIB (RFC 1950) is big-endian, unlike GZIP (RFC 1952).
	binary.BigEndian.PutUint32(z.scratch[:], checksum)
	_, z.err = w.Write(z.scratch[0:4])
	return z.stickyErr()
}

// stickyErr returns z.err again (dupErr).
func (z *writeState) stickyErr() error {
	//gbc:take
	err, keep := dupErr(z.err)
	z.err = keep
	return err
}
