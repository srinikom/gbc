// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package drbg provides cryptographically secure random bytes usable by
// FIPS code.
//
// GBC (M76, docs/design/0077-public-key-crypto.md decision 6): FIPS mode
// is never on (M67), so Read always reads crypto/internal/sysrand, which
// is what Go's Read does when FIPS mode is off. The CTR_DRBG, its
// entropy source and the FIPS self-tests are left out. The testing
// reader (testing/cryptotest.SetGlobalRandom, M76 T7) is guarded by a
// mutex (Go's is a plain global): Read holds it while it reads the
// testing reader.
package drbg

import (
	"gbc/stdlib/gosrc/crypto/internal/sysrand"
	"io"
	"sync"
)

// Read fills b with cryptographically secure random bytes.
//
//gbc:param b=mutview
func Read(b []byte) {
	testingMu.Lock()
	if testingReader != nil {
		testingReader.Read(b)
		testingMu.Unlock()
		return
	}
	testingMu.Unlock()
	sysrand.Read(b)
}

// testingMu guards testingReader.
var testingMu sync.Mutex
var testingReader io.Reader

// SetTestingReader sets a global, deterministic cryptographic randomness source
// for testing purposes. Its Read method must never return an error, it must
// never return short, and it must be safe for concurrent use.
//
// This is only intended to be used by the testing/cryptotest package.
//
// GBC: r is moved in (nil restores the system source).
func SetTestingReader(r io.Reader) {
	testingMu.Lock()
	testingReader = r
	testingMu.Unlock()
}
