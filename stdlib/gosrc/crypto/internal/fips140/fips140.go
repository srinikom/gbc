// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fips140 is the core of Go's FIPS 140-3 module.
//
// GBC (M67, docs/design/0014-stdlib.md amendment of 2026-12-05): GBC's
// library is not a validated module, and FIPS 140-3 mode is always
// off: Enabled is false and Supported returns an error. Where Go would
// enable the mode (GODEBUG=fips140=on, only or debug), a GBC program
// that imports this package panics as it starts instead of running
// without it; other values panic as in Go.
package fips140

import (
	"errors"

	"gbc/stdlib/gosrc/internal/godebug"
)

// Enabled reports whether FIPS 140-3 mode is enabled: never in GBC.
const Enabled = false

var fips140 = godebug.New("#fips140")

func init() {
	switch v := fips140.Value(); v {
	case "on", "only", "debug":
		panic("fips140: GODEBUG setting fips140=" + v + ": FIPS 140-3 mode is not supported by GBC")
	case "off", "":
	default:
		panic("fips140: unknown GODEBUG setting fips140=" + v)
	}
}

// Supported returns an error if FIPS 140-3 mode can't be enabled: in
// GBC, always.
func Supported() error {
	return errors.New("FIPS 140-3 mode is not supported by GBC")
}

// Name returns the module's name.
func Name() string {
	return "Go Cryptographic Module"
}

// Version returns the formal version (such as "v1.0.0") if building against a
// frozen module with GOFIPS140. Otherwise, it returns "latest".
func Version() string {
	return "latest"
}

// RecordApproved is an internal function that records the use of an
// approved service: a no-op in GBC, whose service indicator never
// reports approval (M72).
func RecordApproved() {}

// RecordNonApproved is an internal function that records the use of a
// non-approved service: a no-op in GBC (M72).
func RecordNonApproved() {}

// ResetServiceIndicator clears the service indicator for the running
// goroutine: a no-op in GBC (M72).
func ResetServiceIndicator() {}

// ServiceIndicator reports whether the last service used by the running
// goroutine was approved: never in GBC, which is not a validated module
// (M72).
func ServiceIndicator() bool { return false }
