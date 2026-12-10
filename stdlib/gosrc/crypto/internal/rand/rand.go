// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package rand is crypto/internal/rand of Go 1.26.2 for GBC (M76,
// docs/design/0077-public-key-crypto.md decision 6): Reader reads the
// DRBG, which reads the kernel (FIPS mode is never on, no BoringCrypto).
// GBC has no GODEBUG: cryptocustomrand is always off. CustomReader
// comes with its users. SetTestingReader is imported by
// testing/cryptotest (Go reaches it with go:linkname, GBC allows that
// one import of this internal package: M76 T7).
package rand

import (
	"gbc/stdlib/gosrc/crypto/internal/fips140/drbg"
	"io"
)

type reader struct{}

// Read fills b with random bytes from the DRBG.
//
//gbc:param b=mutview
func (r reader) Read(b []byte) (n int, err error) {
	drbg.Read(b)
	return len(b), nil
}

// Reader is an io.Reader that calls [drbg.Read].
//
// It should be used internally instead of [crypto/rand.Reader], because the
// latter can be set by applications.
var Reader io.Reader = reader{}

// SetTestingReader sets a global, deterministic cryptographic randomness
// source for testing purposes (testing/cryptotest.SetGlobalRandom): r is
// moved in, nil restores the system source.
func SetTestingReader(r io.Reader) {
	drbg.SetTestingReader(r)
}
