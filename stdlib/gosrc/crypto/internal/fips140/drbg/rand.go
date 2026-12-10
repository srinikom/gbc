// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package drbg provides cryptographically secure random bytes usable by
// FIPS code.
//
// GBC (M76, docs/design/0077-public-key-crypto.md decision 6): FIPS mode
// is never on (M67), so Read always reads crypto/internal/sysrand, which
// is what Go's Read does when FIPS mode is off. The CTR_DRBG, its
// entropy source and the FIPS self-tests are left out.
package drbg

import "gbc/stdlib/gosrc/crypto/internal/sysrand"

// Read fills b with cryptographically secure random bytes.
//
//gbc:param b=mutview
func Read(b []byte) {
	sysrand.Read(b)
}
