//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gzip

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Reader borrows its
// stream, as a bufio.Reader does (Go's NewReader returns a pointer). Its
// state is behind a mutex, so Read takes a shared receiver and a Reader
// is an io.Reader. The Header is outside the mutex: only NewReader and
// Reset write it (Go's Read reads later members' headers without
// recording them).

import (
	"io"
	"sync"
)

// A Reader is an [io.Reader] that can be read to retrieve
// uncompressed data from a gzip-format compressed file.
//
// In general, a gzip file can be a concatenation of gzip files,
// each with its own header. Reads from the Reader
// return the concatenation of the uncompressed data of each.
// Only the first header is recorded in the Reader fields.
//
// Gzip files store a length and checksum of the uncompressed data.
// The Reader will return an [ErrChecksum] when [Reader.Read]
// reaches the end of the uncompressed data if it does not
// have the expected length or checksum. Clients should treat data
// returned by [Reader.Read] as tentative until they receive the [io.EOF]
// marking the end of the data.
type Reader[a lifetime] struct {
	Header // valid after NewReader or Reader.Reset
	r      ref[io.Reader, a]
	mu     mutex[readerState] //gbc:guards s
}

type readerState struct {
	s readState
}

// NewReader creates a new [Reader] reading the given reader.
// If r does not also implement [io.ByteReader],
// the decompressor may read more data than necessary from r.
//
// It is the caller's responsibility to call Close on the [Reader] when done.
//
// The [Reader.Header] fields will be valid in the [Reader] returned.
// (GBC: the Reader is returned with the error; Go returns nil.)
func NewReader[a lifetime](r ref[io.Reader, a]) (Reader[a], error) {
	z := Reader[a]{r: r}
	g := z.mu.Lock()
	hdr, err := g.s.reset(r)
	g.Unlock()
	z.Header = hdr
	return z, err
}

// Reset discards the [Reader] z's state and makes it equivalent to the
// result of its original state from [NewReader], but reading from r instead.
// This permits reusing a [Reader] rather than allocating a new one.
func (z mut[Reader[a]]) Reset(r ref[io.Reader, a]) error {
	z.r = r
	g := z.mu.Lock()
	hdr, err := g.s.reset(r)
	g.Unlock()
	z.Header = hdr
	return err
}

// Multistream controls whether the reader supports multistream files.
//
// If enabled (the default), the [Reader] expects the input to be a sequence
// of individually gzipped data streams, each with its own header and
// trailer, ending at EOF. The effect is that the concatenation of a sequence
// of gzipped files is treated as equivalent to the gzip of the concatenation
// of the sequence. This is standard behavior for gzip readers.
//
// Calling Multistream(false) disables this behavior; disabling the behavior
// can be useful when reading file formats that distinguish individual gzip
// data streams or mix gzip data streams with other data streams.
// In this mode, when the [Reader] reaches the end of the data stream,
// [Reader.Read] returns [io.EOF]. The underlying reader must implement [io.ByteReader]
// in order to be left positioned just after the gzip stream.
// To start the next stream, call z.Reset(r) followed by z.Multistream(false).
// If there is no next stream, z.Reset(r) will return [io.EOF].
func (z ref[Reader[a]]) Multistream(ok bool) {
	g := z.mu.Lock()
	g.s.multistream = ok
}

// Read implements [io.Reader], reading uncompressed bytes from its underlying reader.
func (z ref[Reader[a]]) Read(p mutview[byte]) (n int, err error) {
	g := z.mu.Lock()
	return g.s.read(z.r, p)
}

// Close closes the [Reader]. It does not close the underlying reader.
// In order for the GZIP checksum to be verified, the reader must be
// fully consumed until the [io.EOF].
func (z ref[Reader[a]]) Close() error {
	g := z.mu.Lock()
	return g.s.close()
}
