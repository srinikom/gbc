//go:build !gbc

// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nistec

// GBC (M76): the Go twin of generatortable_gbc.go (read for its
// signatures only): it rebuilds the table on every call.

func p224GeneratorSelect(p *P224Point, i int, n uint8) {
	table := new([p224ElementLength * 2]p224Table)
	base := NewP224Point()
	base.SetGenerator()
	for i := 0; i < p224ElementLength*2; i++ {
		for j := 0; j < 15; j++ {
			pt := NewP224Point()
			if j == 0 {
				pt.Set(base)
			} else {
				pt.Add(table[i][j-1], base)
			}
			table[i][j] = pt
		}
		base.Double(base)
		base.Double(base)
		base.Double(base)
		base.Double(base)
	}
	table[i].Select(p, n)
}

func p384GeneratorSelect(p *P384Point, i int, n uint8) {
	table := new([p384ElementLength * 2]p384Table)
	base := NewP384Point()
	base.SetGenerator()
	for i := 0; i < p384ElementLength*2; i++ {
		for j := 0; j < 15; j++ {
			pt := NewP384Point()
			if j == 0 {
				pt.Set(base)
			} else {
				pt.Add(table[i][j-1], base)
			}
			table[i][j] = pt
		}
		base.Double(base)
		base.Double(base)
		base.Double(base)
		base.Double(base)
	}
	table[i].Select(p, n)
}

func p521GeneratorSelect(p *P521Point, i int, n uint8) {
	table := new([p521ElementLength * 2]p521Table)
	base := NewP521Point()
	base.SetGenerator()
	for i := 0; i < p521ElementLength*2; i++ {
		for j := 0; j < 15; j++ {
			pt := NewP521Point()
			if j == 0 {
				pt.Set(base)
			} else {
				pt.Add(table[i][j-1], base)
			}
			table[i][j] = pt
		}
		base.Double(base)
		base.Double(base)
		base.Double(base)
		base.Double(base)
	}
	table[i].Select(p, n)
}

func p256GeneratorSelect(p *p256AffinePoint, i int, n uint8) {
	tables := new([43]p256AffineTable)
	decodeP256GeneratorTables(tables)
	tables[i].Select(p, n)
}
