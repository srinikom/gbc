// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flatecore

import "io"

// Input is the compressed stream as Go's decompressors see it: the
// stream itself when it is an io.ByteReader (read one byte at a time,
// so nothing past the compressed data is consumed), else a
// bufio.Reader over it (blocks of 4096 bytes). The stream is not held:
// each call is given it, borrowed by the caller (gzip's Reader) or
// owned by it (flate.NewReader's).
type Input struct {
	buf      [4096]byte
	r, w     int
	err      error
	byteMode bool
}

// Reset empties the buffer and notes whether src is an io.ByteReader.
//
//gbc:param src=ref
func (in *Input) Reset(src io.Reader) {
	_, ok := src.(io.ByteReader)
	in.r, in.w = 0, 0
	in.err = nil
	in.byteMode = ok
}

// ByteFrom returns the next byte of src (io.ByteReader.ReadByte on the
// stream, or bufio.Reader.ReadByte: a buffered error is returned once).
//
//gbc:param src=ref
func (in *Input) ByteFrom(src io.Reader) (byte, error) {
	if in.byteMode {
		// src.ReadByte(): a one-byte Read of bytes.Reader,
		// strings.Reader or bytes.Buffer is the same
		var one [1]byte
		for i := 100; i > 0; i-- {
			n, err := src.Read(one[:])
			if n > 0 {
				return one[0], nil
			}
			if err != nil {
				return 0, err
			}
		}
		return 0, io.ErrNoProgress
	}
	for in.r == in.w {
		if in.err != nil {
			return 0, in.readErr()
		}
		in.fill(src)
	}
	c := in.buf[in.r]
	in.r++
	return c, nil
}

// ReadSome is the stream's Read, or bufio.Reader.Read.
//
//gbc:param src=ref
func (in *Input) ReadSome(src io.Reader, p []byte) (n int, err error) {
	if in.byteMode {
		return src.Read(p)
	}
	n = len(p)
	if n == 0 {
		if in.r < in.w {
			return 0, nil
		}
		return 0, in.readErr()
	}
	if in.r == in.w {
		if in.err != nil {
			return 0, in.readErr()
		}
		if len(p) >= len(in.buf) {
			// Large read, empty buffer.
			// Read directly into p to avoid copy.
			n, in.err = src.Read(p)
			if n < 0 {
				panic("bufio: reader returned negative count from Read")
			}
			return n, in.readErr()
		}
		// One read.
		in.r = 0
		in.w = 0
		n, in.err = src.Read(in.buf[:])
		if n < 0 {
			panic("bufio: reader returned negative count from Read")
		}
		if n == 0 {
			return 0, in.readErr()
		}
		in.w += n
	}
	// copy as much as we can
	n = copy(p, in.buf[in.r:in.w])
	in.r += n
	return n, nil
}

// ReadFull is io.ReadFull from the stream (through the buffer).
//
//gbc:param src=ref
func (in *Input) ReadFull(src io.Reader, buf []byte) (n int, err error) {
	min := len(buf)
	for n < min && err == nil {
		var nn int
		nn, err = in.ReadSome(src, buf[n:])
		n += nn
	}
	if n >= min {
		err = nil
	} else if n > 0 && err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// readErr returns the buffered error once (bufio.Reader.readErr).
func (in *Input) readErr() error {
	//gbc:take
	err := in.err
	in.err = nil
	return err
}

// fill reads a new block (bufio.Reader.fill on an empty buffer).
//
//gbc:param src=ref
func (in *Input) fill(src io.Reader) {
	in.r, in.w = 0, 0
	for i := 100; i > 0; i-- {
		n, err := src.Read(in.buf[:])
		if n < 0 || n > len(in.buf) {
			panic("bufio: reader returned negative count from Read")
		}
		in.w = n
		if err != nil {
			in.err = err
			return
		}
		if n > 0 {
			return
		}
	}
	in.err = io.ErrNoProgress
}
