//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

// GBC syntax (M71, 0015 amendment of 2026-12-05): a Reader borrows its
// stream, as a bufio.Reader does (Go's NewReader returns a pointer). Its
// state is behind a mutex, so Read takes a shared receiver and a Reader
// is an io.Reader.

import (
	"io"
	"sync"
)

// Reader provides sequential access to the contents of a tar archive.
// Reader.Next advances to the next file in the archive (including the first),
// and then Reader can be treated as an io.Reader to access the file's data.
type Reader[a lifetime] struct {
	r  ref[io.Reader, a]
	mu mutex[readerState] //gbc:guards s
}

type readerState struct {
	s readState
}

// NewReader creates a new [Reader] reading from r.
func NewReader[a lifetime](r ref[io.Reader, a]) Reader[a] {
	return Reader[a]{r: r}
}

// Next advances to the next entry in the tar archive.
// The Header.Size determines how many bytes can be read for the next file.
// Any remaining data in the current file is automatically discarded.
// At the end of the archive, Next returns the error io.EOF.
//
// If Next encounters a non-local name (as defined by [filepath.IsLocal])
// and the GODEBUG environment variable contains `tarinsecurepath=0`,
// Next returns the header with an [ErrInsecurePath] error.
// A future version of Go may introduce this behavior by default.
// Programs that want to accept non-local names can ignore
// the [ErrInsecurePath] error and use the returned header.
func (tr ref[Reader[a]]) Next() (*Header, error) {
	g := tr.mu.Lock()
	return g.s.nextHeader(tr.r)
}

// Read reads from the current file in the tar archive.
// It returns (0, io.EOF) when it reaches the end of that file,
// until [Next] is called to advance to the next file.
//
// If the current file is sparse, then the regions marked as a hole
// are read back as NUL-bytes.
//
// Calling Read on special types like [TypeLink], [TypeSymlink], [TypeChar],
// [TypeBlock], [TypeDir], and [TypeFifo] returns (0, [io.EOF]) regardless of what
// the [Header.Size] claims.
func (tr ref[Reader[a]]) Read(b mutview[byte]) (int, error) {
	g := tr.mu.Lock()
	return g.s.read(tr.r, b)
}
