// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fips140 reports whether FIPS 140-3 mode is enabled.
//
// GBC (M85, docs/design/0064-out-of-scope-packages.md): GBC's library is
// not a validated module and FIPS 140-3 mode is always off
// (crypto/internal/fips140, M67): Enabled and Enforced are false,
// Version is "latest" (Go's value without a frozen module) and
// WithoutEnforcement calls f. GODEBUG=fips140=on, only or debug makes
// the program panic as it starts instead of running without the mode.
package fips140

import "gbc/stdlib/gosrc/crypto/internal/fips140"

// Enabled reports whether the cryptography libraries are operating in
// FIPS 140-3 mode: never in GBC.
func Enabled() bool {
	return fips140.Enabled
}

// Enforced reports whether FIPS 140-3 mode is enforced, in which
// non-approved cryptography returns an error or panics: never in GBC.
func Enforced() bool {
	return false
}

// Version returns the FIPS 140-3 Go Cryptographic Module version: GBC
// builds against no frozen module, so it is "latest", as in Go.
func Version() string {
	return "latest"
}

// WithoutEnforcement disables FIPS 140-3 enforcement while running f:
// nothing is enforced in GBC, so it calls f.
func WithoutEnforcement(f func()) {
	f()
}
