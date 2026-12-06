//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gzip

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Writer borrows its
// writer, as a bufio.Writer does (Go's NewWriter returns a pointer). Its
// state is behind a mutex, so Write takes a shared receiver and a
// Writer is an io.Writer. The Header is outside the mutex: set it
// before the first Write, Flush or Close, as in Go.

import (
	"io"
	"sync"
)

// A Writer is an io.WriteCloser.
// Writes to a Writer are compressed and written to w.
type Writer[a lifetime] struct {
	Header // written at first call to Write, Flush, or Close
	w      ref[io.Writer, a]
	mu     mutex[writerState] //gbc:guards s
}

type writerState struct {
	s writeState
}

// NewWriter returns a new [Writer].
// Writes to the returned writer are compressed and written to w.
//
// It is the caller's responsibility to call Close on the [Writer] when done.
// Writes may be buffered and not flushed until Close.
//
// Callers that wish to set the fields in Writer.Header must do so before
// the first call to Write, Flush, or Close.
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	z, _ := NewWriterLevel(w, DefaultCompression)
	return z
}

// NewWriterLevel is like [NewWriter] but specifies the compression level instead
// of assuming [DefaultCompression].
//
// The compression level can be [DefaultCompression], [NoCompression], [HuffmanOnly]
// or any integer value between [BestSpeed] and [BestCompression] inclusive.
// The error returned will be nil if the level is valid.
// (GBC: with an invalid level the Writer is returned with the error and
// fails every call; Go returns nil.)
func NewWriterLevel[a lifetime](w ref[io.Writer, a], level int) (Writer[a], error) {
	z := Writer[a]{Header: Header{OS: 255}, w: w}
	g := z.mu.Lock()
	err := g.s.init(level)
	g.Unlock()
	return z, err
}

// Reset discards the [Writer] z's state and makes it equivalent to the
// result of its original state from [NewWriter] or [NewWriterLevel], but
// writing to w instead. This permits reusing a [Writer] rather than
// allocating a new one.
func (z mut[Writer[a]]) Reset(w ref[io.Writer, a]) {
	z.w = w
	z.Header = Header{OS: 255}
	g := z.mu.Lock()
	level := g.s.level
	g.s.init(level)
}

// Write writes a compressed form of p to the underlying [io.Writer]. The
// compressed bytes are not necessarily flushed until the [Writer] is closed.
func (z ref[Writer[a]]) Write(p view[byte]) (int, error) {
	g := z.mu.Lock()
	return g.s.write(z.w, &z.Header, p)
}

// Flush flushes any pending compressed data to the underlying writer.
//
// It is useful mainly in compressed network protocols, to ensure that
// a remote reader has enough data to reconstruct a packet. Flush does
// not return until the data has been written. If the underlying
// writer returns an error, Flush returns that error.
//
// In the terminology of the zlib library, Flush is equivalent to Z_SYNC_FLUSH.
func (z ref[Writer[a]]) Flush() error {
	g := z.mu.Lock()
	return g.s.flush(z.w, &z.Header)
}

// Close closes the [Writer] by flushing any unwritten data to the underlying
// [io.Writer] and writing the GZIP footer.
// It does not close the underlying [io.Writer].
func (z ref[Writer[a]]) Close() error {
	g := z.mu.Lock()
	return g.s.close(z.w, &z.Header)
}
