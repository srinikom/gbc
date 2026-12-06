//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zlib

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Writer borrows its
// writer, as a bufio.Writer does (Go's NewWriter returns a pointer). Its
// state is behind a mutex, so Write takes a shared receiver and a
// Writer is an io.Writer.

import (
	"io"
	"sync"
)

// A Writer takes data written to it and writes the compressed
// form of that data to an underlying writer (see [NewWriter]).
type Writer[a lifetime] struct {
	w  ref[io.Writer, a]
	mu mutex[writerState] //gbc:guards s
}

type writerState struct {
	s writeState
}

// NewWriter creates a new [Writer].
// Writes to the returned Writer are compressed and written to w.
//
// It is the caller's responsibility to call Close on the Writer when done.
// Writes may be buffered and not flushed until Close.
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	var none []byte
	z, _ := NewWriterLevelDict(w, DefaultCompression, none[:])
	return z
}

// NewWriterLevel is like [NewWriter] but specifies the compression level instead
// of assuming [DefaultCompression].
//
// The compression level can be [DefaultCompression], [NoCompression], [HuffmanOnly]
// or any integer value between [BestSpeed] and [BestCompression] inclusive.
// The error returned will be nil if the level is valid.
func NewWriterLevel[a lifetime](w ref[io.Writer, a], level int) (Writer[a], error) {
	var none []byte
	return NewWriterLevelDict(w, level, none[:])
}

// NewWriterLevelDict is like [NewWriterLevel] but specifies a dictionary to
// compress with.
//
// The dictionary may be nil. If not, its contents should not be modified until
// the Writer is closed. (GBC: the dictionary is copied; an empty one is
// none.)
func NewWriterLevelDict[a lifetime](w ref[io.Writer, a], level int, dict view[byte]) (Writer[a], error) {
	z := Writer[a]{w: w}
	g := z.mu.Lock()
	err := g.s.init(level, dict)
	g.Unlock()
	return z, err
}

// Reset clears the state of the [Writer] z such that it is equivalent to its
// initial state from [NewWriterLevel] or [NewWriterLevelDict], but instead writing
// to w.
func (z mut[Writer[a]]) Reset(w ref[io.Writer, a]) {
	z.w = w
	g := z.mu.Lock()
	g.s.reset()
}

// Write writes a compressed form of p to the underlying [io.Writer]. The
// compressed bytes are not necessarily flushed until the [Writer] is closed or
// explicitly flushed.
func (z ref[Writer[a]]) Write(p view[byte]) (n int, err error) {
	g := z.mu.Lock()
	return g.s.write(z.w, p)
}

// Flush flushes the Writer to its underlying [io.Writer].
func (z ref[Writer[a]]) Flush() error {
	g := z.mu.Lock()
	return g.s.flush(z.w)
}

// Close closes the Writer, flushing any unwritten data to the underlying
// [io.Writer], but does not close the underlying io.Writer.
func (z ref[Writer[a]]) Close() error {
	g := z.mu.Lock()
	return g.s.close(z.w)
}
