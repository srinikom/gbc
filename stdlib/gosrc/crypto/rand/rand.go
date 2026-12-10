// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package rand implements a cryptographically secure
// random number generator.
//
// GBC (M72, docs/design/0062-crypto-primitives.md decision 5): Read and
// Reader read getrandom(2) (Go's go through its DRBG, seeded from
// the same source); Reader cannot be replaced (GBC globals are read-only).
// Both read through crypto/internal/fips140/drbg.Read, so
// testing/cryptotest.SetGlobalRandom's source replaces them in a test
// (M76 T7), as Go's replaces Reader.
// Int and Prime (util.go) are Go's over GBC's math/big (M73).
package rand

import (
	"gbc/stdlib/gosrc/crypto/internal/fips140/drbg"
	"io"
)

// reader is the default Reader.
type reader struct{}

//gbc:param b=mutview
func (r *reader) Read(b []byte) (n int, err error) {
	drbg.Read(b)
	return len(b), nil
}

// Reader is a global, shared instance of a cryptographically
// secure random number generator. It is safe for concurrent use.
//
// On Linux, Reader uses getrandom(2).
var Reader io.Reader = &reader{}

// Read fills b with cryptographically secure random bytes. It never returns
// an error, and always fills b entirely.
//
// Read calls [io.ReadFull] on [Reader] and crashes the program irrecoverably if
// an error is returned. The default Reader uses operating system APIs that are
// documented to never return an error on all but legacy Linux systems.
//
// GBC: it panics if the kernel cannot provide random bytes.
//
//gbc:param b=mutview
func Read(b []byte) (n int, err error) {
	drbg.Read(b)
	return len(b), nil
}
