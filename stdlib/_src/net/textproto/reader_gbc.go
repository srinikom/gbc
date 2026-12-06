//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textproto

// GBC syntax (M75 T2, docs/design/0069-net-extras.md decision 2): a
// Reader owns the bufio.Reader it is given, which borrows its source;
// the methods are Go's, written as calls of reader.go's functions on
// the owned bufio.Reader.

import (
	"bufio"
	"io"
	"math"
)

// A Reader implements convenience methods for reading requests
// or responses from a text protocol network connection.
type Reader[a lifetime] struct {
	R bufio.Reader[a]
}

// NewReader returns a new [Reader] reading from r, which it owns (GBC:
// Go keeps the *bufio.Reader; using r afterwards is "use of moved
// value").
//
// To avoid denial of service attacks, the provided [bufio.Reader]
// should be reading from an [io.LimitReader] or similar Reader to bound
// the size of responses.
func NewReader[a lifetime](r bufio.Reader[a]) Reader[a] {
	return Reader[a]{R: r}
}

// ReadLine reads a single line from r,
// eliding the final \n or \r\n from the returned string.
func (r mut[Reader[a]]) ReadLine() (string, error) {
	line, err := readLineSlice(mut(r.R), -1)
	return string(line), err
}

// ReadLineBytes is like [Reader.ReadLine] but returns a []byte instead of a string.
func (r mut[Reader[a]]) ReadLineBytes() ([]byte, error) {
	return readLineSlice(mut(r.R), -1)
}

// ReadContinuedLine reads a possibly continued line from r,
// eliding the final trailing ASCII white space.
// Lines after the first are considered continuations if they
// begin with a space or tab character. In the returned data,
// continuation lines are separated from the previous line
// only by a single space: the newline and leading white space
// are removed.
//
// Empty lines are never continued.
func (r mut[Reader[a]]) ReadContinuedLine() (string, error) {
	line, err := readContinuedLineSlice(mut(r.R), -1, 0)
	return string(line), err
}

// ReadContinuedLineBytes is like [Reader.ReadContinuedLine] but
// returns a []byte instead of a string.
func (r mut[Reader[a]]) ReadContinuedLineBytes() ([]byte, error) {
	return readContinuedLineSlice(mut(r.R), -1, 0)
}

// ReadCodeLine reads a response code line of the form
//
//	code message
//
// where code is a three-digit status code and the message
// extends to the rest of the line.
//
// If the prefix of the status does not match the digits in expectCode,
// ReadCodeLine returns with err set to &Error{code, message}.
// If the response is multi-line, ReadCodeLine returns an error.
//
// An expectCode <= 0 disables the check of the status code.
func (r mut[Reader[a]]) ReadCodeLine(expectCode int) (int, string, error) {
	return readCodeLineOnly(mut(r.R), expectCode)
}

// ReadResponse reads a multi-line response of the form:
//
//	code-message line 1
//	code-message line 2
//	...
//	code message line n
//
// where code is a three-digit status code. Each line in message is
// separated by a newline (\n).
//
// If the prefix of the status does not match the digits in expectCode,
// ReadResponse returns with err set to &Error{code, message}.
//
// An expectCode <= 0 disables the check of the status code.
func (r mut[Reader[a]]) ReadResponse(expectCode int) (int, string, error) {
	return readResponse(mut(r.R), expectCode)
}

// DotReader returns a new [io.Reader] that satisfies Reads using the
// decoded text of a dot-encoded block read from r.
//
// GBC: the whole block is read and decoded when DotReader is called;
// the returned reader owns the decoded bytes and returns its error
// (io.ErrUnexpectedEOF if the block ended early) after them, then
// io.EOF, as Go's.
func (r mut[Reader[a]]) DotReader() io.Reader {
	b, err := readDot(mut(r.R))
	return newDotBytes(b, err)
}

// ReadDotBytes reads a dot-encoding and returns the decoded data.
func (r mut[Reader[a]]) ReadDotBytes() ([]byte, error) {
	return readDot(mut(r.R))
}

// ReadDotLines reads a dot-encoding and returns a slice
// containing the decoded lines, with the final \r\n or \n elided from each.
func (r mut[Reader[a]]) ReadDotLines() ([]string, error) {
	return readDotLines(mut(r.R))
}

// ReadMIMEHeader reads a MIME-style header from r.
// The header is a sequence of possibly continued Key: Value lines
// ending in a blank line.
// The returned map m maps [CanonicalMIMEHeaderKey](key) to a
// sequence of values in the same order encountered in the input.
func (r mut[Reader[a]]) ReadMIMEHeader() (MIMEHeader, error) {
	return readMIMEHeader(mut(r.R), math.MaxInt64, math.MaxInt64)
}
