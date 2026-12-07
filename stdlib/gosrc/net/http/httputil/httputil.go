// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package httputil provides HTTP utility functions, complementing the
// more common ones in the net/http package.
//
// GBC (M75 T8, docs/design/0069-net-extras.md decision 7): Go 1.26.2's
// httputil.go, dump.go and reverseproxy.go, and net/http/internal's
// chunked.go. Edits: the chunked reader owns its source and buffers it
// itself (no bufio.Reader, which would borrow it), its state behind a
// mutex (io.Reader takes a shared receiver) with errors kept as kinds;
// dumps read the body into memory and use Request.Write and
// Response.Write (no Transport and pipe); ReverseProxy buffers the
// response, and its Rewrite, Director, ModifyResponse and ErrorHandler
// are lock-guarded closures (reverseproxy_gbc.go, GBC syntax, with
// ServeHTTP; the steps that call no hook stay Go in reverseproxy.go);
// see docs/limitations.md.
package httputil

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"sync"
)

const maxLineLength = 4096 // Go's bufio.Reader size, which bounds a chunk line

// ErrLineTooLong is returned when reading malformed chunked data
// with lines that are too long.
var ErrLineTooLong = errors.New("header line too long")

// NewChunkedReader returns a new chunkedReader that translates the data read from r
// out of HTTP "chunked" format before returning it.
// The chunkedReader returns [io.EOF] when the final 0-length chunk is read.
//
// NewChunkedReader is not needed by normal applications. The http package
// automatically decodes chunking when reading response bodies.
func NewChunkedReader(r io.Reader) io.Reader {
	return &chunkedReader{r: r}
}

type chunkedReader struct {
	r  io.Reader
	mu sync.Mutex //gbc:guards s
	s  chunkedState
}

// error kinds of chunkedState (GBC keeps no error values in the state).
const (
	errNone = iota
	errEOF
	errUnexpectedEOF
	errLineTooLong
	errMsg
)

type chunkedState struct {
	buf      []byte // read from r, not consumed (Go's bufio.Reader)
	rKind    int    // pending error of r
	rMsg     string
	n        uint64 // unread bytes in chunk
	kind     int    // cr.err
	msg      string
	checkEnd bool  // whether need to check for \r\n chunk footer
	excess   int64 // "excessive" chunk overhead, for malicious sender detection
}

func makeErr(kind int, msg string) error {
	switch kind {
	case errEOF:
		return io.EOF
	case errUnexpectedEOF:
		return io.ErrUnexpectedEOF
	case errLineTooLong:
		return ErrLineTooLong
	case errMsg:
		return errors.New(msg)
	}
	return nil
}

func (s *chunkedState) setErr(kind int, msg string) {
	s.kind = kind
	s.msg = msg
}

// fill reads once from r into the buffer (bufio.Reader.fill); it
// records r's error.
//
//gbc:param r=ref
func (s *chunkedState) fill(r io.Reader) {
	if s.rKind != errNone {
		return
	}
	p := make([]byte, maxLineLength-len(s.buf))
	n, err := r.Read(p)
	s.buf = append(s.buf, p[:n]...)
	if err != nil {
		if err == io.EOF {
			s.rKind = errEOF
		} else {
			s.rKind = errMsg
			s.rMsg = err.Error()
		}
	}
}

// readErr returns r's pending error and clears it (bufio.Reader.readErr).
func (s *chunkedState) readErr() (int, string) {
	k, m := s.rKind, s.rMsg
	s.rKind = errNone
	s.rMsg = ""
	return k, m
}

// readChunkLine is Go's over the state's buffer.
//
//gbc:param r=ref
func (s *chunkedState) readChunkLine(r io.Reader) ([]byte, int, string) {
	var p []byte
	for {
		if i := bytes.IndexByte(s.buf, '\n'); i >= 0 {
			p = append([]byte(nil), s.buf[:i+1]...)
			s.buf = append([]byte(nil), s.buf[i+1:]...)
			break
		}
		if len(s.buf) >= maxLineLength {
			s.buf = nil
			return nil, errLineTooLong, ""
		}
		if s.rKind != errNone {
			k, m := s.readErr()
			if k == errEOF {
				k = errUnexpectedEOF
			}
			return nil, k, m
		}
		s.fill(r)
	}
	if idx := bytes.IndexByte(p, '\r'); idx == -1 {
		return nil, errMsg, "chunked line ends with bare LF"
	} else if idx != len(p)-2 {
		return nil, errMsg, "invalid CR in chunked line"
	}
	p = append([]byte(nil), p[:len(p)-2]...) // trim CRLF

	if len(p) >= maxLineLength {
		return nil, errLineTooLong, ""
	}
	return p, errNone, ""
}

//gbc:param r=ref
func (s *chunkedState) beginChunk(r io.Reader) {
	line, k, m := s.readChunkLine(r)
	if k != errNone {
		s.setErr(k, m)
		return
	}
	s.excess += int64(len(line)) + 2 // header, plus \r\n after the chunk data
	n, msg := parseHexUint(removeChunkExtension(trimTrailingWhitespace(line)))
	if msg != "" {
		s.setErr(errMsg, msg)
		return
	}
	s.n = n
	// A sender who sends one byte per chunk will send 5 bytes of
	// overhead for every byte of data. ("1\r\nX\r\n" to send "X".)
	// We want to allow this, since streaming a byte at a time can be legitimate.
	//
	// A sender can use chunk extensions to add arbitrary amounts of additional
	// data per byte read. ("1;very long extension\r\nX\r\n" to send "X".)
	// We don't want to disallow extensions (although we discard them),
	// but we also don't want to allow a sender to reduce the signal/noise ratio
	// arbitrarily.
	//
	// We track the amount of excess overhead read,
	// and produce an error if it grows too large.
	//
	// Currently, we say that we're willing to accept 16 bytes of overhead per chunk,
	// plus twice the amount of real data in the chunk.
	s.excess -= 16 + (2 * int64(s.n))
	s.excess = max(s.excess, 0)
	if s.excess > 16*1024 {
		s.setErr(errMsg, "chunked encoding contains too much non-data")
	}
	if s.n == 0 {
		s.setErr(errEOF, "")
	}
}

func (s *chunkedState) chunkHeaderAvailable() bool {
	return bytes.IndexByte(s.buf, '\n') >= 0
}

// readFull2 is io.ReadFull(cr.r, cr.buf[:2]) over the buffer.
//
//gbc:param r=ref
func (s *chunkedState) readFull2(r io.Reader) (string, int, string) {
	for len(s.buf) < 2 {
		if s.rKind != errNone {
			got := len(s.buf)
			s.buf = nil
			k, m := s.readErr()
			if k == errEOF && got > 0 {
				k = errUnexpectedEOF
			}
			return "", k, m
		}
		s.fill(r)
	}
	two := string(s.buf[:2])
	s.buf = append([]byte(nil), s.buf[2:]...)
	return two, errNone, ""
}

// read is bufio.Reader.Read over the buffer: buffered bytes first,
// else one read of r.
//
//gbc:param r=ref b=mutview
func (s *chunkedState) read(r io.Reader, b []byte, off int, max int) (int, int, string) {
	if len(s.buf) == 0 {
		if s.rKind != errNone {
			return 0, 0, ""
		}
		s.fill(r)
		if len(s.buf) == 0 {
			k, m := s.readErr()
			return 0, k, m
		}
	}
	n := len(s.buf)
	if n > max {
		n = max
	}
	copy(b[off:off+n], s.buf[:n])
	s.buf = append([]byte(nil), s.buf[n:]...)
	return n, errNone, ""
}

func (cr *chunkedReader) Read(b []uint8) (n int, err error) {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	for cr.s.kind == errNone {
		if cr.s.checkEnd {
			if n > 0 && len(cr.s.buf) < 2 {
				// We have some data. Return early (per the io.Reader
				// contract) instead of potentially blocking while
				// reading more.
				break
			}
			two, k, m := cr.s.readFull2(cr.r)
			if k == errNone {
				if two != "\r\n" {
					cr.s.setErr(errMsg, "malformed chunked encoding")
					break
				}
			} else {
				if k == errEOF {
					k = errUnexpectedEOF
				}
				cr.s.setErr(k, m)
				break
			}
			cr.s.checkEnd = false
		}
		if cr.s.n == 0 {
			if n > 0 && !cr.s.chunkHeaderAvailable() {
				// We've read enough. Don't potentially block
				// reading a new chunk header.
				break
			}
			cr.s.beginChunk(cr.r)
			continue
		}
		if len(b)-n == 0 {
			break
		}
		max := len(b) - n
		if uint64(max) > cr.s.n {
			max = int(cr.s.n)
		}
		n0, k, m := cr.s.read(cr.r, b, n, max)
		n += n0
		cr.s.n -= uint64(n0)
		if k != errNone {
			if k == errEOF {
				k = errUnexpectedEOF
			}
			cr.s.setErr(k, m)
		} else if cr.s.n == 0 {
			// If we're at the end of a chunk, read the next two
			// bytes to verify they are "\r\n".
			cr.s.checkEnd = true
		}
	}
	return n, makeErr(cr.s.kind, cr.s.msg)
}

func trimTrailingWhitespace(b []byte) []byte {
	for len(b) > 0 && isOWS(b[len(b)-1]) {
		b = b[:len(b)-1]
	}
	return b
}

func isOWS(b byte) bool {
	return b == ' ' || b == '\t'
}

// removeChunkExtension removes any chunk-extension from p.
// For example,
//
//	"0" => "0"
//	"0;token" => "0"
//	"0;token=val" => "0"
//	`0;token="quoted string"` => "0"
func removeChunkExtension(p []byte) []byte {
	if i := bytes.IndexByte(p, ';'); i >= 0 {
		return p[:i]
	}
	return p
}

// NewChunkedWriter returns a new chunkedWriter that translates writes into HTTP
// "chunked" format before writing them to w. Closing the returned chunkedWriter
// sends the final 0-length chunk that marks the end of the stream but does
// not send the final CRLF that appears after trailers; trailers and the last
// CRLF must be written separately.
//
// NewChunkedWriter is not needed by normal applications. The http
// package adds chunking automatically if handlers don't set a
// Content-Length header. Using NewChunkedWriter inside a handler
// would result in double chunking or chunking with a Content-Length
// length, both of which are wrong.
func NewChunkedWriter(w io.Writer) io.WriteCloser {
	return &chunkedWriter{w}
}

// Writing to chunkedWriter translates to writing in HTTP chunked Transfer
// Encoding wire format to the underlying Wire chunkedWriter.
type chunkedWriter struct {
	Wire io.Writer
}

// Write the contents of data as one chunk to Wire.
// NOTE: Note that the corresponding chunk-writing procedure in Conn.Write has
// a bug since it does not check for success of [io.WriteString]
func (cw *chunkedWriter) Write(data []byte) (n int, err error) {

	// Don't send 0-length data. It looks like EOF for chunked encoding.
	if len(data) == 0 {
		return 0, nil
	}

	if _, err = cw.Wire.Write([]byte(strconv.FormatInt(int64(len(data)), 16) + "\r\n")); err != nil {
		return 0, err
	}
	if n, err = cw.Wire.Write(data); err != nil {
		return
	}
	if n != len(data) {
		err = io.ErrShortWrite
		return
	}
	_, err = cw.Wire.Write([]byte("\r\n"))
	return
}

func (cw *chunkedWriter) Close() error {
	_, err := cw.Wire.Write([]byte("0\r\n"))
	return err
}

func parseHexUint(v []byte) (n uint64, msg string) {
	if len(v) == 0 {
		return 0, "empty hex number for chunk length"
	}
	for i, b := range v {
		switch {
		case '0' <= b && b <= '9':
			b = b - '0'
		case 'a' <= b && b <= 'f':
			b = b - 'a' + 10
		case 'A' <= b && b <= 'F':
			b = b - 'A' + 10
		default:
			return 0, "invalid byte in chunk length"
		}
		if i == 16 {
			return 0, "http chunk length too large"
		}
		n <<= 4
		n |= uint64(b)
	}
	return
}
