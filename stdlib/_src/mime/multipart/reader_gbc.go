//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package multipart

// GBC syntax (M75 T4, docs/design/0069-net-extras.md decision 3): a
// Reader borrows its source through the bufio.Reader it holds; its
// methods are Go's, written as calls of multipart.go's functions.

import (
	"bufio"
	"io"
)

// Reader is an iterator over parts in a MIME multipart body.
// Reader's underlying parser consumes its input as needed. Seeking
// isn't supported.
type Reader[a lifetime] struct {
	br   bufio.Reader[a]
	core readerCore
}

// NewReader creates a new multipart [Reader] reading from r using the
// given MIME boundary (GBC: the Reader borrows r).
//
// The boundary is usually obtained from the "boundary" parameter of
// the message's "Content-Type" header. Use [mime.ParseMediaType] to
// parse such headers.
func NewReader[a lifetime](r ref[io.Reader, a], boundary string) Reader[a] {
	return Reader[a]{br: bufio.NewReaderSize(r, peekBufferSize), core: newReaderCore(&boundary)}
}

// NextPart returns the next part in the multipart or an error.
// When there are no more parts, the error [io.EOF] is returned.
//
// As a special case, if the "Content-Transfer-Encoding" header
// has a value of "quoted-printable", that header is instead
// hidden and the body is transparently decoded during Read calls.
func (r mut[Reader[a]]) NextPart() (*Part, error) {
	return r.core.nextPart(mut(r.br), false, maxMIMEHeaderSize, maxMIMEHeaders())
}

// NextRawPart returns the next part in the multipart or an error.
// When there are no more parts, the error [io.EOF] is returned.
//
// Unlike [Reader.NextPart], it does not have special handling for
// "Content-Transfer-Encoding: quoted-printable".
func (r mut[Reader[a]]) NextRawPart() (*Part, error) {
	return r.core.nextPart(mut(r.br), true, maxMIMEHeaderSize, maxMIMEHeaders())
}

// ReadForm parses an entire multipart message whose parts have
// a Content-Disposition of "form-data".
// It stores up to maxMemory bytes + 10MB (reserved for non-file parts)
// in memory. File parts are kept in memory too (GBC: Go stores those
// that do not fit on disk in temporary files).
// It returns [ErrMessageTooLarge] if all non-file parts can't be stored in
// memory.
func (r mut[Reader[a]]) ReadForm(maxMemory int64) (*Form, error) {
	return r.core.readForm(mut(r.br), maxMemory)
}
