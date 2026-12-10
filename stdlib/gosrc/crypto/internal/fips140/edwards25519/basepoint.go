//go:build !gbc

// Copyright (c) 2019 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package edwards25519

// The basepoint tables, built the first time they are used.
//
// GBC (M76, docs/design/0077-public-key-crypto.md decision 4): Go keeps
// them in package-level structs filled behind a sync.Once and returns
// pointers into them; GBC keeps each in a once[T] cell
// (basepoint_gbc.go: Do builds it, Get reads it, 0072 decision 1) and
// the callers select from it through these two functions. This file is
// the Go twin, for go vet and Go builds of stdlib/gosrc, which rebuilds
// the table on each call (GBC's lowering cannot prove a Go sync.Once
// over this code, and building the tables at start-up instead would
// cost every program importing the package ~18 ms).

// basepointSelectInto sets dest to x * 256^i * B, where -8 <= x <= 8,
// in constant time. (Go stand-in: builds table i on each call.)
func basepointSelectInto(dest *affineCached, i int, x int8) {
	p := NewGeneratorPoint()
	for j := 0; j < 8*i; j++ {
		p.Add(p, p)
	}
	var table affineLookupTable
	table.FromP3(p)
	table.SelectInto(dest, x)
}

// basepointNafSelectInto sets dest to x * B, for odd x with 0 < x < 2^7
// (in variable time). (Go stand-in: builds the table on each call.)
func basepointNafSelectInto(dest *affineCached, x int8) {
	var table nafLookupTable8
	table.FromP3(NewGeneratorPoint())
	table.SelectInto(dest, x)
}
