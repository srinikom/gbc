// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package hash: GBC standard library (docs/design/0037-utility-packages.md,
// M41 T5), written in Go and lowered by go run ./stdlib/lower. The
// interfaces of Go's hash package; Cloner and XOF are left out.
//
// Write is io.Writer's (a shared receiver in GBC): implementations keep
// their state behind a mutex, so a Hash is also an io.Writer for
// fmt.Fprintf and io.Copy, as in Go.
package hash

import "io"

// Hash is the common interface implemented by all hash functions.
type Hash interface {
	// Write (via the embedded io.Writer interface) adds more data to the
	// running hash. It never returns an error.
	io.Writer

	// Sum appends the current hash to b and returns the resulting slice.
	// It does not change the underlying hash state.
	//
	//gbc:param b=own
	Sum(b []byte) []byte

	// Reset resets the Hash to its initial state.
	Reset()

	// Size returns the number of bytes Sum will return.
	Size() int

	// BlockSize returns the hash's underlying block size.
	BlockSize() int
}

// Hash32 is the common interface implemented by all 32-bit hash
// functions.
type Hash32 interface {
	Hash
	Sum32() uint32
}

// Hash64 is the common interface implemented by all 64-bit hash
// functions.
type Hash64 interface {
	Hash
	Sum64() uint64
}
