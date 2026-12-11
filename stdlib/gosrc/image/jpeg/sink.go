// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package jpeg

import (
	"errors"
	"io"
)

// sink buffers the encoder's writer w, which is passed to each call
// (GBC, M82 T6): Go's bufio.Writer of 4096 bytes, and the first error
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

// dupErr splits a stored error into the one returned and the one kept
// (GBC: an error has one owner): io's sentinels are returned as
// themselves; another error is returned itself and an error with the
// same message is kept.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrShortWrite:
		return io.ErrShortWrite, io.ErrShortWrite
	}
	keep = errors.New(err.Error())
	return err, keep
}
