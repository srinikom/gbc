// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package csv

// GBC (M70 T5): Reader and Writer buffer the caller's reader and writer
// themselves, as bufio.Reader and bufio.Writer do for Go's csv (a field
// of GBC's library bufio types would be a borrowing struct inside a
// borrowing struct). The behavior is bufio's: ReadString's line and
// error, a 4096-byte write buffer; a write error is kept for Error and
// WriteAll (and reported once).

import (
	"bytes"
	"io"
	"unicode/utf8"
)

const bufSize = 4096

// readString returns the input up to and including the next '\n', or
// what is left and the reader's error (bufio.Reader.ReadString).
func (r *Reader) readString() ([]byte, error) {
	var line []byte
	empty := 0
	for {
		if r.bpos < r.bend {
			if i := bytes.IndexByte(r.buf[r.bpos:r.bend], '\n'); i >= 0 {
				line = append(line, r.buf[r.bpos:r.bpos+i+1]...)
				r.bpos += i + 1
				return line, nil
			}
			line = append(line, r.buf[r.bpos:r.bend]...)
			r.bpos = r.bend
		}
		if r.rerr != nil {
			// (returned once, as bufio's: the next call reads again)
			//gbc:take
			return line, r.rerr
		}
		if len(r.buf) == 0 {
			r.buf = make([]byte, bufSize)
		}
		n, err := r.r.Read(r.buf)
		r.bpos, r.bend = 0, n
		if err != nil {
			r.rerr = err
		} else if n == 0 {
			if empty++; empty >= 100 {
				r.rerr = io.ErrNoProgress
			}
		}
	}
}

// flush writes the buffered data (bufio.Writer.Flush); the first
// error is kept for Error (bufio.Writer's is sticky; GBC's error is
// returned once).
func (w *Writer) flush() {
	if w.err != nil || len(w.buf) == 0 {
		return
	}
	n, err := w.w.Write(w.buf)
	if n < len(w.buf) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
		return
	}
	w.buf = w.buf[:0]
}

// The writes are buffered: their errors are reported by Error and
// WriteAll, as bufio's are after a Flush.
func (w *Writer) writeString(s string) (int, error) {
	w.buf = append(w.buf, s...)
	if len(w.buf) >= bufSize {
		w.flush()
	}
	return len(s), nil
}

func (w *Writer) writeByte(c byte) error {
	w.buf = append(w.buf, c)
	if len(w.buf) >= bufSize {
		w.flush()
	}
	return nil
}

func (w *Writer) writeRune(r rune) (int, error) {
	var b [utf8.UTFMax]byte
	n := utf8.EncodeRune(b[:], r)
	w.buf = append(w.buf, b[:n]...)
	if len(w.buf) >= bufSize {
		w.flush()
	}
	return n, nil
}
