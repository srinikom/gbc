// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bzip2

import (
	"errors"
	"io"
)

// inBuf buffers the compressed stream, as Go's bufio.Reader does: one
// byte per Read when the stream is an io.ByteReader (Go calls its
// ReadByte, reading nothing past the data), else blocks of 4096 bytes
// (GBC, M71).
type inBuf struct {
	buf      [4096]byte
	r, w     int
	err      error
	byteMode bool
}

// readByte returns the next byte of src (bufio.Reader.ReadByte: an
// error is returned once).
//
//gbc:param src=ref
func (b *inBuf) readByte(src io.Reader) (byte, error) {
	for b.r == b.w {
		if b.err != nil {
			//gbc:take
			err := b.err
			b.err = nil
			return 0, err
		}
		b.fill(src)
	}
	c := b.buf[b.r]
	b.r++
	return c, nil
}

// fill reads a new block (bufio.Reader.fill on an empty buffer).
//
//gbc:param src=ref
func (b *inBuf) fill(src io.Reader) {
	b.r, b.w = 0, 0
	n := len(b.buf)
	if b.byteMode {
		n = 1
	}
	for i := 100; i > 0; i-- {
		m, err := src.Read(b.buf[:n])
		if m < 0 || m > n {
			panic("bufio: reader returned negative count from Read")
		}
		b.w = m
		if err != nil {
			b.err = err
			return
		}
		if m > 0 {
			return
		}
	}
	b.err = io.ErrNoProgress
}

// dupErr splits a stored error into the one a Read that fails again
// returns and the one kept for the next call, as Go returns its stored
// error each time (GBC, M71). A GBC error has one owner and cannot be
// cloned: io's sentinels and StructuralErrors are returned as
// themselves; another error is returned itself and an error with the
// same message is kept.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF, io.ErrUnexpectedEOF
	}
	if se, ok := err.(StructuralError); ok {
		msg := string(se)
		return StructuralError(msg), StructuralError(msg)
	}
	keep = errors.New(err.Error())
	return err, keep
}
