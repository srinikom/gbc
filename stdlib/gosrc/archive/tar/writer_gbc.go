//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Writer borrows its
// writer, as a bufio.Writer does (Go's NewWriter returns a pointer). Its
// state is behind a mutex, so Write takes a shared receiver and a
// Writer is an io.Writer.

import (
	"io"
	"io/fs"
	"sync"
)

// Writer provides sequential writing of a tar archive.
// [Writer.WriteHeader] begins a new file with the provided [Header],
// and then Writer can be treated as an io.Writer to supply that file's data.
type Writer[a lifetime] struct {
	w  ref[io.Writer, a]
	mu mutex[writerState] //gbc:guards s
}

type writerState struct {
	s writeState
}

// NewWriter creates a new Writer writing to w.
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	return Writer[a]{w: w}
}

// Flush finishes writing the current file's block padding.
// The current file must be fully written before Flush can be called.
//
// This is unnecessary as the next call to [Writer.WriteHeader] or [Writer.Close]
// will implicitly flush out the file's padding.
func (tw ref[Writer[a]]) Flush() error {
	g := tw.mu.Lock()
	return g.s.flush(tw.w)
}

// WriteHeader writes hdr and prepares to accept the file's contents.
// The Header.Size determines how many bytes can be written for the next file.
// If the current file is not fully written, then this returns an error.
// This implicitly flushes any padding necessary before writing the header.
func (tw ref[Writer[a]]) WriteHeader(hdr ref[Header]) error {
	g := tw.mu.Lock()
	return g.s.writeHeader(tw.w, hdr)
}

// Write writes to the current file in the tar archive.
// Write returns the error [ErrWriteTooLong] if more than
// Header.Size bytes are written after [Writer.WriteHeader].
//
// Calling Write on special types like [TypeLink], [TypeSymlink], [TypeChar],
// [TypeBlock], [TypeDir], and [TypeFifo] returns (0, [ErrWriteTooLong]) regardless
// of what the [Header.Size] claims.
func (tw ref[Writer[a]]) Write(b view[byte]) (int, error) {
	g := tw.mu.Lock()
	return g.s.write(tw.w, b)
}

// Close closes the tar archive by flushing the padding, and writing the footer.
// If the current file (from a prior call to [Writer.WriteHeader]) is not fully written,
// then this returns an error.
func (tw ref[Writer[a]]) Close() error {
	g := tw.mu.Lock()
	return g.s.close(tw.w)
}

// AddFS adds the files from fs.FS to the archive.
// It walks the directory tree starting at the root of the filesystem
// adding each file to the tar archive while maintaining the directory structure.
func (tw ref[Writer[a]]) AddFS(fsys ref[fs.FS]) error {
	return addFS(tw, fsys)
}
