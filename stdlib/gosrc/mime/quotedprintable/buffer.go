// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package quotedprintable

// GBC (M70 T7): the Reader buffers the caller's reader itself, as
// bufio.Reader does for Go's (a field of GBC's library bufio type would
// be a borrowing struct inside a borrowing struct). readSlice is
// bufio.Reader.ReadSlice with the default 4096-byte buffer, returning a
// copy of the line.

import (
	"bufio"
	"bytes"
	"io"
)

const bufSize = 4096

// readSlice returns the input up to and including the next '\n'; at
// the reader's error, what is left and the error (returned once, as
// bufio's); with 4096 bytes and no '\n', those bytes and
// bufio.ErrBufferFull.
//
//gbc:locked mu
func (r *Reader) readSlice() ([]byte, error) {
	if len(r.s.buf) == 0 {
		r.s.buf = make([]byte, bufSize)
	}
	s := 0 // search start
	for {
		if i := bytes.IndexByte(r.s.buf[r.s.bpos+s:r.s.bend], '\n'); i >= 0 {
			i += s
			line := append([]byte(nil), r.s.buf[r.s.bpos:r.s.bpos+i+1]...)
			r.s.bpos += i + 1
			return line, nil
		}
		if r.s.berr != nil {
			line := append([]byte(nil), r.s.buf[r.s.bpos:r.s.bend]...)
			r.s.bpos = r.s.bend
			return line, r.s.takeBerr()
		}
		if r.s.bend-r.s.bpos >= len(r.s.buf) {
			r.s.bpos = r.s.bend
			return append([]byte(nil), r.s.buf...), bufio.ErrBufferFull
		}
		s = r.s.bend - r.s.bpos
		r.fill()
	}
}

// fill reads a new chunk into the buffer (bufio.Reader.fill).
//
//gbc:locked mu
func (r *Reader) fill() {
	if r.s.bpos > 0 {
		// GBC: a loop, copy cannot borrow one slice twice
		for k := 0; k < r.s.bend-r.s.bpos; k++ {
			r.s.buf[k] = r.s.buf[r.s.bpos+k]
		}
		r.s.bend -= r.s.bpos
		r.s.bpos = 0
	}
	for i := 100; i > 0; i-- {
		n, err := r.r.Read(r.s.buf[r.s.bend:])
		if n < 0 {
			panic("bufio: reader returned negative count from Read")
		}
		r.s.bend += n
		if err != nil {
			r.s.berr = err
			return
		}
		if n > 0 {
			return
		}
	}
	r.s.berr = io.ErrNoProgress
}

// takeBerr returns the reader's error and clears it (bufio's readErr).
func (s *readerState) takeBerr() error {
	//gbc:take
	return s.berr
}

// takeRerr returns the last read error and clears it (GBC: returned
// once).
func (s *readerState) takeRerr() error {
	//gbc:take
	return s.rerr
}
