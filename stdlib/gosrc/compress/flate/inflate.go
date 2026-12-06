// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package flate implements the DEFLATE compressed data format, described in
// RFC 1951.  The [compress/gzip] and [compress/zlib] packages implement access
// to DEFLATE-based file formats.
//
// GBC standard library (M71): Go 1.26.2's API over a hand port of its
// implementation in compress/internal/flatecore (the decompressor's
// pointers to sibling tables have no GBC form: M68 T11), with Go's
// algorithms, so the bytes are Go's. io.Reader's Read takes a shared
// receiver in GBC, so the reader keeps its state behind a mutex;
// NewReader and NewReaderDict return interfaces, which cannot hold a
// borrow in GBC, so the reader owns its stream
// (docs/design/0015-stdlib-io.md, amendment of 2026-12-05).
package flate

import (
	"gbc/stdlib/gosrc/compress/internal/flatecore"
	"io"
	"strconv"
	"sync"
)

// A CorruptInputError reports the presence of corrupt input at a given offset.
type CorruptInputError int64

func (e CorruptInputError) Error() string {
	return "flate: corrupt input before offset " + strconv.FormatInt(int64(e), 10)
}

// An InternalError reports an error in the flate code itself.
type InternalError string

func (e InternalError) Error() string { return "flate: internal error: " + string(e) }

// A ReadError reports an error encountered while reading input.
//
// Deprecated: No longer returned.
type ReadError struct {
	Offset int64 // byte offset where error occurred
	Err    error // error returned by underlying Read
}

func (e *ReadError) Error() string {
	return "flate: read error at offset " + strconv.FormatInt(e.Offset, 10) + ": " + e.Err.Error()
}

// A WriteError reports an error encountered while writing output.
//
// Deprecated: No longer returned.
type WriteError struct {
	Offset int64 // byte offset where error occurred
	Err    error // error returned by underlying Write
}

func (e *WriteError) Error() string {
	return "flate: write error at offset " + strconv.FormatInt(e.Offset, 10) + ": " + e.Err.Error()
}

// Resetter resets a ReadCloser returned by [NewReader] or [NewReaderDict]
// to switch to a new underlying [Reader]. This permits reusing a ReadCloser
// instead of allocating a new one.
type Resetter interface {
	// Reset discards any buffered data and resets the Resetter as if it was
	// newly initialized with the given reader.
	Reset(r io.Reader, dict []byte) error
}

// The actual read interface needed by [NewReader].
// If the passed in io.Reader does not also have ReadByte,
// the [NewReader] will introduce its own buffering.
type Reader interface {
	io.Reader
	io.ByteReader
}

// decompressor is the ReadCloser NewReader returns: its state behind a
// mutex.
type decompressor struct {
	mu sync.Mutex //gbc:guards s
	s  readState
}

// readState is a decompressor's state: the stream it owns, Go's
// bufio.Reader over it, and the DEFLATE state.
type readState struct {
	src io.Reader
	in  flatecore.Input
	d   flatecore.Decompressor
}

func (f *decompressor) Read(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, err := f.s.d.Read(&f.s.in, f.s.src, b)
	return n, convErr(err)
}

func (f *decompressor) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return convErr(f.s.d.Close())
}

func (f *decompressor) Reset(r io.Reader, dict []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.s.in.Reset(r)
	f.s.src = r
	f.s.d.Reset(dict)
	return nil
}

// convErr gives flatecore's errors flate's types.
func convErr(err error) error {
	if e, ok := err.(flatecore.CorruptInputError); ok {
		v := int64(e)
		return CorruptInputError(v)
	}
	if e, ok := err.(flatecore.InternalError); ok {
		v := string(e)
		return InternalError(v)
	}
	return err
}

// NewReader returns a new ReadCloser that can be used
// to read the uncompressed version of r.
// If r does not also implement [io.ByteReader],
// the decompressor may read more data than necessary from r.
// The reader returns [io.EOF] after the final block in the DEFLATE stream has
// been encountered. Any trailing data after the final block is ignored.
//
// The [io.ReadCloser] returned by NewReader also implements [Resetter].
func NewReader(r io.Reader) io.ReadCloser {
	return NewReaderDict(r, []byte{}) // (GBC: a view is never nil)
}

// NewReaderDict is like [NewReader] but initializes the reader
// with a preset dictionary. The returned reader behaves as if
// the uncompressed data stream started with the given dictionary,
// which has already been read. NewReaderDict is typically used
// to read data compressed by [NewWriterDict].
//
// The ReadCloser returned by NewReaderDict also implements [Resetter].
func NewReaderDict(r io.Reader, dict []byte) io.ReadCloser {
	f := new(decompressor)
	f.Reset(r, dict)
	return f
}
