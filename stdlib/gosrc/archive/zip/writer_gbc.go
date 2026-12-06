//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zip

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Writer borrows its
// writer, as a bufio.Writer does (Go's NewWriter returns a pointer), and
// keeps its state behind a mutex. Create, CreateHeader and CreateRaw
// return the Writer itself, whose Write writes the current entry: a
// value cannot hold a borrow of a Writer, which holds one itself (Go
// returns a writer of the entry).

import (
	"io"
	"sync"
)

// Writer implements a zip file writer.
type Writer[a lifetime] struct {
	w  ref[io.Writer, a]
	mu mutex[writerState] //gbc:guards s
}

type writerState struct {
	s writeState
}

// NewWriter returns a new [Writer] writing a zip file to w.
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	return Writer[a]{w: w}
}

// SetOffset sets the offset of the beginning of the zip data within the
// underlying writer. It should be used when the zip data is appended to an
// existing file, such as a binary executable.
// It must be called before any data is written.
func (w ref[Writer[a]]) SetOffset(n int64) {
	g := w.mu.Lock()
	g.s.SetOffset(n)
}

// Flush flushes any buffered data to the underlying writer.
// Calling Flush is not normally necessary; calling Close is sufficient.
func (w ref[Writer[a]]) Flush() error {
	g := w.mu.Lock()
	return g.s.flush(w.w)
}

// SetComment sets the end-of-central-directory comment field.
// It can only be called before [Writer.Close].
func (w ref[Writer[a]]) SetComment(comment ref[string]) error {
	g := w.mu.Lock()
	return g.s.SetComment(comment)
}

// Close finishes writing the zip file by writing the central directory.
// It does not close the underlying writer.
func (w ref[Writer[a]]) Close() error {
	g := w.mu.Lock()
	return g.s.close(w.w)
}

// Create adds a file to the zip file using the provided name.
// It returns a Writer to which the file contents should be written.
// The file contents will be compressed using the [Deflate] method.
// The name must be a relative path: it must not start with a drive
// letter (e.g. C:) or leading slash, and only forward slashes are
// allowed. To create a directory instead of a file, add a trailing
// slash to the name. Duplicate names will not overwrite previous entries
// and are appended to the zip file.
// The file's contents must be written before the next call to [Writer.Create],
// [Writer.CreateHeader], or [Writer.Close].
func (w ref[Writer[a]]) Create(name ref[string]) (ref[Writer[a]], error) {
	fh := FileHeader{
		Name:   clone(*name),
		Method: Deflate,
	}
	g := w.mu.Lock()
	return w, g.s.createHeader(w.w, &fh)
}

// CreateHeader adds a file to the zip archive using the provided [FileHeader]
// for the file metadata. The returned Writer (the Writer itself in GBC)
// writes the file's contents, which must be written before the next call
// to [Writer.Create], [Writer.CreateHeader], [Writer.CreateRaw], or
// [Writer.Close]. GBC: the FileHeader is copied; Go's writer fills in
// the caller's.
func (w ref[Writer[a]]) CreateHeader(fh ref[FileHeader]) (ref[Writer[a]], error) {
	g := w.mu.Lock()
	return w, g.s.createHeader(w.w, fh)
}

// CreateRaw adds a file to the zip archive using the provided [FileHeader] and
// returns a Writer to which the file contents should be written. The
// file's contents must be written before the next call to [Writer.Create],
// [Writer.CreateHeader], [Writer.CreateRaw], or [Writer.Close].
//
// In contrast to [Writer.CreateHeader], the bytes passed to Writer are not compressed.
func (w ref[Writer[a]]) CreateRaw(fh ref[FileHeader]) (ref[Writer[a]], error) {
	g := w.mu.Lock()
	return w, g.s.createRaw(w.w, fh)
}

// Copy copies the file f (obtained from a [Reader]) into w. It copies the raw
// form directly bypassing decompression, compression, and validation.
func (w ref[Writer[a]]) Copy(f ref[File]) error {
	g := w.mu.Lock()
	return g.s.copyFile(w.w, f)
}

// Write writes to the current entry (Go: the writer Create, CreateHeader
// or CreateRaw returned).
func (w ref[Writer[a]]) Write(p view[byte]) (int, error) {
	g := w.mu.Lock()
	return g.s.write(w.w, p)
}
