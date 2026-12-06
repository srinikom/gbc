//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package multipart

// GBC syntax (M75 T4, docs/design/0069-net-extras.md decision 4): a
// Writer borrows its stream; the io.Writer CreatePart returns owns a
// buffer it shares with the Writer (arc[mutex[partBuf]]), whose bytes
// the Writer writes to the stream at the next CreatePart or Close.

import (
	"errors"
	"io"
	"net/textproto"
)

// A Writer generates multipart messages.
type Writer[a lifetime] struct {
	w        ref[io.Writer, a]
	boundary string
	started  bool                  // a part was created (Go: lastpart != nil)
	last     []arc[mutex[partBuf]] // the open part, if any
}

// partBuf is a part's bytes not yet written to the stream.
type partBuf struct {
	data   []byte
	closed bool
}

// part is the io.Writer of one part.
type part struct {
	b arc[mutex[partBuf]]
}

// Write appends d to the part's bytes (written to the stream at the
// Writer's next CreatePart or Close).
func (p ref[part]) Write(d view[byte]) (int, error) {
	g := p.b.Lock()
	if g.closed {
		return 0, errors.New("multipart: can't write to finished part")
	}
	g.data = append(g.data, d...)
	return len(d), nil
}

// NewWriter returns a new multipart [Writer] with a random boundary,
// writing to w (GBC: the Writer borrows w).
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	return Writer[a]{w: w, boundary: randomBoundary()}
}

// Boundary returns the [Writer]'s boundary.
func (w ref[Writer[a]]) Boundary() string {
	return clone(w.boundary)
}

// SetBoundary overrides the [Writer]'s default randomly-generated
// boundary separator with an explicit value.
//
// SetBoundary must be called before any parts are created, may only
// contain certain ASCII characters, and must be non-empty and
// at most 70 bytes long.
func (w mut[Writer[a]]) SetBoundary(boundary string) error {
	if w.started {
		return errors.New("mime: SetBoundary called after write")
	}
	if err := checkBoundary(&boundary); err != nil {
		return err
	}
	w.boundary = boundary
	return nil
}

// FormDataContentType returns the Content-Type for an HTTP
// multipart/form-data with this [Writer]'s Boundary.
func (w ref[Writer[a]]) FormDataContentType() string {
	return formDataContentType(clone(w.boundary))
}

// flushLast closes the open part and writes its bytes to the stream
// (Go's lastpart.close, with the writes Go made through the part).
func (w mut[Writer[a]]) flushLast() error {
	if len(w.last) == 0 {
		return nil
	}
	b := clone(w.last[0])
	w.last = nil
	g := b.Lock()
	g.closed = true
	if len(g.data) == 0 {
		return nil
	}
	_, err := w.w.Write(g.data[:])
	return err
}

// CreatePart creates a new multipart section with the provided
// header. The body of the part should be written to the returned
// [Writer]. After calling CreatePart, any previous part may no longer
// be written to.
func (w mut[Writer[a]]) CreatePart(header textproto.MIMEHeader) (io.Writer, error) {
	if err := w.flushLast(); err != nil {
		return nil, err
	}
	h := partHeader(&w.boundary, !w.started, &header)
	w.started = true
	if _, err := w.w.Write(h[:]); err != nil {
		return nil, err
	}
	b := arc(mutex(partBuf{}))
	w.last = append(w.last, clone(b))
	var p io.Writer = new(part{b: b})
	return p, nil
}

// CreateFormFile is a convenience wrapper around [Writer.CreatePart]. It creates
// a new form-data header with the provided field name and file name.
func (w mut[Writer[a]]) CreateFormFile(fieldname, filename string) (io.Writer, error) {
	return w.CreatePart(formFileHeader(&fieldname, &filename))
}

// CreateFormField calls [Writer.CreatePart] with a header using the
// given field name.
func (w mut[Writer[a]]) CreateFormField(fieldname string) (io.Writer, error) {
	return w.CreatePart(formFieldHeader(&fieldname))
}

// WriteField calls [Writer.CreateFormField] and then writes the given value.
func (w mut[Writer[a]]) WriteField(fieldname, value string) error {
	p, err := w.CreateFormField(fieldname)
	if err != nil {
		return err
	}
	b := []byte(value)
	_, err = p.Write(b[:])
	return err
}

// Close finishes the multipart message and writes the trailing
// boundary end line to the output.
func (w mut[Writer[a]]) Close() error {
	if err := w.flushLast(); err != nil {
		return err
	}
	w.started = false // Go: lastpart = nil
	end := []byte("\r\n--" + w.boundary + "--\r\n")
	_, err := w.w.Write(end[:])
	return err
}
