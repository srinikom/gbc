// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

// The buffering and scanning of a Decoder, adapted from Go's
// encoding/json (stream.go readValue, refill): the reads themselves are
// in stream_gbc.go, which borrows the reader.

import "io"

// A decoderState is a Decoder's input buffer and scanner.
type decoderState struct {
	buf     []byte
	scanp   int   // start of unread data in buf
	pos     int   // scan position of the value being read
	scanned int64 // amount of data already scanned
	scan    scanner
	d       decodeState
}

// startValue starts reading a value at scanp.
func (s *decoderState) startValue() {
	s.scan.reset()
	s.pos = s.scanp
}

// scanBuffered scans the buffered input for the end of the value: it
// returns the value's length and true when it is complete, or a syntax
// error.
func (s *decoderState) scanBuffered() (int, bool, error) {
	for ; s.pos < len(s.buf); s.pos++ {
		c := s.buf[s.pos]
		s.scan.bytes++
		switch s.scan.step(c) {
		case scanEnd:
			// scanEnd is delayed one byte so we decrement
			// the scanner bytes count by 1 to ensure that
			// this value is correct in the next call of Decode.
			s.scan.bytes--
			return s.pos - s.scanp, true, nil
		case scanEndObject, scanEndArray:
			// scanEnd is delayed one byte.
			// We might block trying to get that byte from src,
			// so instead invent a space byte.
			if s.scan.stateEndValue(' ') == scanEnd {
				s.pos++
				return s.pos - s.scanp, true, nil
			}
		case scanError:
			return 0, false, s.scan.syntaxError()
		}
	}
	return 0, false, nil
}

// atEOF ends the value at the end of the input: its length, or
// io.ErrUnexpectedEOF in a value, io.EOF before one.
func (s *decoderState) atEOF() (int, error) {
	if s.scan.step(' ') == scanEnd {
		return s.pos - s.scanp, nil
	}
	if nonSpace(s.buf) {
		return 0, io.ErrUnexpectedEOF
	}
	return 0, io.EOF
}

// compact drops the consumed input before more is read.
func (s *decoderState) compact() {
	if s.scanp > 0 {
		s.scanned += int64(s.scanp)
		n := len(s.buf) - s.scanp
		for i := 0; i < n; i++ {
			s.buf[i] = s.buf[s.scanp+i]
		}
		s.buf = s.buf[:n]
		s.pos -= s.scanp
		s.scanp = 0
	}
}

// add appends input read from the reader.
func (s *decoderState) add(p []byte) {
	s.buf = append(s.buf, p...)
}

// load gives the decodeState the value of length n at scanp.
func (s *decoderState) load(n int) {
	s.d.init(s.buf[s.scanp : s.scanp+n])
	s.scanp += n
}

// skipSpace skips white space at scanp: the next byte, or false if the
// buffer has none.
func (s *decoderState) skipSpace() (byte, bool) {
	for s.scanp < len(s.buf) {
		c := s.buf[s.scanp]
		if !isSpace(c) {
			return c, true
		}
		s.scanp++
	}
	return 0, false
}

func nonSpace(b []byte) bool {
	for _, c := range b {
		if !isSpace(c) {
			return true
		}
	}
	return false
}
