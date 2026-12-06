//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flate

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Writer borrows its
// writer, as a bufio.Writer does (Go's NewWriter returns a pointer). The
// compressor is behind a mutex, so Write takes a shared receiver and a
// Writer is an io.Writer; it compresses into its own buffer, which each
// call writes to the borrowed writer before it returns (Go's bytes; the
// number of underlying Write calls may differ). NewWriter with an
// invalid level returns a Writer whose every call fails (Go: nil).

import (
	"compress/internal/flatecore"
	"io"
	"sync"
)

// A Writer takes data written to it and writes the compressed
// form of that data to an underlying writer (see [NewWriter]).
type Writer[a lifetime] struct {
	w  ref[io.Writer, a]
	mu mutex[writerState] //gbc:guards c
}

type writerState struct {
	c flatecore.Compressor
}

// NewWriter returns a new [Writer] compressing data at the given level.
// Following zlib, levels range from 1 ([BestSpeed]) to 9 ([BestCompression]);
// higher levels typically run slower but compress more. Level 0
// ([NoCompression]) does not attempt any compression; it only adds the
// necessary DEFLATE framing.
// Level -1 ([DefaultCompression]) uses the default compression level.
// Level -2 ([HuffmanOnly]) will use Huffman compression only, giving
// a very fast compression for all types of input, but sacrificing considerable
// compression efficiency.
//
// If level is in the range [-2, 9] then the error returned will be nil.
// Otherwise the error returned will be non-nil.
func NewWriter[a lifetime](w ref[io.Writer, a], level int) (Writer[a], error) {
	z := Writer[a]{w: w}
	g := z.mu.Lock()
	var none []byte
	err := g.c.Init(level, none[:], false)
	g.Unlock()
	return z, err
}

// NewWriterDict is like [NewWriter] but initializes the new
// [Writer] with a preset dictionary. The returned [Writer] behaves
// as if the dictionary had been written to it without producing
// any compressed output. The compressed data written to w
// can only be decompressed by a reader initialized with the
// same dictionary (see [NewReaderDict]).
func NewWriterDict[a lifetime](w ref[io.Writer, a], level int, dict view[byte]) (Writer[a], error) {
	z := Writer[a]{w: w}
	g := z.mu.Lock()
	err := g.c.Init(level, dict, true)
	g.Unlock()
	return z, err
}

// Write writes data to w, which will eventually write the
// compressed form of data to its underlying writer.
func (w ref[Writer[a]]) Write(data view[byte]) (n int, err error) {
	g := w.mu.Lock()
	n, err = g.c.Write(data)
	if derr := g.c.Drain(w.w); derr != nil {
		return 0, derr
	}
	return n, err
}

// Flush flushes any pending data to the underlying writer.
// It is useful mainly in compressed network protocols, to ensure that
// a remote reader has enough data to reconstruct a packet.
// Flush does not return until the data has been written.
// Calling Flush when there is no pending data still causes the [Writer]
// to emit a sync marker of at least 4 bytes.
// If the underlying writer returns an error, Flush returns that error.
//
// In the terminology of the zlib library, Flush is equivalent to Z_SYNC_FLUSH.
func (w ref[Writer[a]]) Flush() error {
	g := w.mu.Lock()
	err := g.c.Flush()
	if derr := g.c.Drain(w.w); derr != nil {
		return derr
	}
	return err
}

// Close flushes and closes the writer.
func (w ref[Writer[a]]) Close() error {
	g := w.mu.Lock()
	err := g.c.Close()
	if derr := g.c.Drain(w.w); derr != nil {
		return derr
	}
	return err
}

// Reset discards the writer's state and makes it equivalent to
// the result of [NewWriter] or [NewWriterDict] called with dst
// and w's level and dictionary.
func (w mut[Writer[a]]) Reset(dst ref[io.Writer, a]) {
	w.w = dst
	g := w.mu.Lock()
	g.c.Reset()
}
