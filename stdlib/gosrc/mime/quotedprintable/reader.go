// Copyright 2012 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package quotedprintable implements quoted-printable encoding as specified by
// RFC 2045.
package quotedprintable

// GBC standard library (M70): Go 1.26.2's source, lowered by go run
// ./stdlib/lower. Edits: Reader and Writer are //gbc:borrows structs
// over the caller's reader and writer; the Reader buffers the reader
// itself (readSlice, bufio.Reader.ReadSlice's behavior, in buffer.go)
// and keeps its own copy of the current line, consumed through an
// offset; that state is behind a mutex (io.Reader's Read takes a shared
// receiver in GBC) and the helpers run under Read's lock
// (//gbc:locked); a read error is returned once (Go's stays sticky), as
// GBC's bufio.

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

// Reader is a quoted-printable decoder.
//
//gbc:borrows
type Reader struct {
	r  io.Reader
	mu sync.Mutex //gbc:guards s
	s  readerState
}

// readerState is a Reader's state (GBC: behind Reader.mu).
type readerState struct {
	buf  []byte // GBC: bufio.Reader's buffer
	bpos int
	bend int
	berr error

	rerr error  // last read error
	line []byte // to be consumed before more of br
	lp   int    // GBC: line[lp:] is still to be consumed
}

// NewReader returns a quoted-printable reader, decoding from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{
		r: r,
	}
}

func fromHex(b byte) (byte, error) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', nil
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, nil
	// Accept badly encoded bytes.
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, nil
	}
	return 0, fmt.Errorf("quotedprintable: invalid hex byte 0x%02x", b)
}

func readHexByte(v []byte) (b byte, err error) {
	if len(v) < 2 {
		return 0, io.ErrUnexpectedEOF
	}
	var hb, lb byte
	if hb, err = fromHex(v[0]); err != nil {
		return 0, err
	}
	if lb, err = fromHex(v[1]); err != nil {
		return 0, err
	}
	return hb<<4 | lb, nil
}

func isQPDiscardWhitespace(r rune) bool {
	switch r {
	case '\n', '\r', ' ', '\t':
		return true
	}
	return false
}

var (
	crlf       = []byte("\r\n")
	lf         = []byte("\n")
	softSuffix = []byte("=")
	lwspChar   = " \t"
)

// Read reads and decodes quoted-printable data from the underlying reader.
func (r *Reader) Read(p []byte) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Deviations from RFC 2045:
	// 1. in addition to "=\r\n", "=\n" is also treated as soft line break.
	// 2. it will pass through a '\r' or '\n' not preceded by '=', consistent
	//    with other broken QP encoders & decoders.
	// 3. it accepts soft line-break (=) at end of message (issue 15486); i.e.
	//    the final byte read from the underlying reader is allowed to be '=',
	//    and it will be silently ignored.
	// 4. it takes = as literal = if not followed by two hex digits
	//    but not at end of line (issue 13219).
	for len(p) > 0 {
		if r.s.lp == len(r.s.line) {
			if r.s.rerr != nil {
				return n, r.s.takeRerr()
			}
			r.nextLine()
			continue
		}
		b := r.s.line[r.s.lp]

		switch {
		case b == '=':
			b, err = readHexByte(r.s.line[r.s.lp+1:])
			if err != nil {
				if len(r.s.line)-r.s.lp >= 2 && r.s.line[r.s.lp+1] != '\r' && r.s.line[r.s.lp+1] != '\n' {
					// Take the = as a literal =.
					b = '='
					break
				}
				return n, err
			}
			r.s.lp += 2 // 2 of the 3; other 1 is done below
		case b == '\t' || b == '\r' || b == '\n':
			break
		case b >= 0x80:
			// As an extension to RFC 2045, we accept
			// values >= 0x80 without complaint. Issue 22597.
			break
		case b < ' ' || b > '~':
			return n, fmt.Errorf("quotedprintable: invalid unescaped byte 0x%02x in body", b)
		}
		p[0] = b
		p = p[1:]
		r.s.lp++
		n++
	}
	return n, nil
}

// nextLine reads the next line into r.s.line (GBC: Go's Read does this
// inline on a slice of bufio's buffer).
//
//gbc:locked mu
func (r *Reader) nextLine() {
	whole, err := r.readSlice()
	r.s.rerr = err

	// Does the line end in CRLF instead of just LF?
	hasLF := bytes.HasSuffix(whole, lf)
	hasCR := bytes.HasSuffix(whole, crlf)
	k := len(bytes.TrimRightFunc(whole, isQPDiscardWhitespace))
	r.s.lp = 0
	if k > 0 && whole[k-1] == '=' { // bytes.HasSuffix(line, softSuffix)
		rightStripped := bytes.TrimLeft(whole[k:], lwspChar)
		k--
		if !bytes.HasPrefix(rightStripped, lf) && !bytes.HasPrefix(rightStripped, crlf) &&
			!(len(rightStripped) == 0 && k > 0 && r.s.rerr == io.EOF) {
			r.s.rerr = fmt.Errorf("quotedprintable: invalid bytes after =: %q", rightStripped)
		}
		r.s.line = append([]byte(nil), whole[:k]...)
	} else if hasLF {
		r.s.line = append([]byte(nil), whole[:k]...)
		if hasCR {
			r.s.line = append(r.s.line, '\r', '\n')
		} else {
			r.s.line = append(r.s.line, '\n')
		}
	} else {
		r.s.line = append([]byte(nil), whole[:k]...)
	}
}
