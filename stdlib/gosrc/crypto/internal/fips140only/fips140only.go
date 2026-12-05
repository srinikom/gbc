// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fips140only reports FIPS 140-only mode, in which
// non-approved cryptography returns an error or panics.
//
// GBC (M67, docs/design/0014-stdlib.md amendment of 2026-12-05): the
// mode is never enforced (crypto/internal/fips140 is always off), and
// no GBC implementation is FIPS-approved: ApprovedHash and
// ApprovedRandomReader report false, which matters only where Enforced
// is true.
package fips140only

import (
	"hash"
	"io"
)

// Enforced reports whether FIPS 140-only mode is enabled and enforced, in which non-approved
// cryptography returns an error or panics: never in GBC.
func Enforced() bool {
	return false
}

// ApprovedHash reports whether h is a FIPS-approved hash: none is in GBC.
func ApprovedHash(h hash.Hash) bool {
	return false
}

// ApprovedRandomReader reports whether r is the FIPS-approved random
// source: none is in GBC.
func ApprovedRandomReader(r io.Reader) bool {
	return false
}
