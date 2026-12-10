//go:build gbc

// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nistec

// GBC (M76, docs/design/0077-public-key-crypto.md decision 4): the
// generator tables of P-224, P-256, P-384 and P-521 are package-level once[T]
// cells built on first use (Go: package-level pointers set behind a
// sync.Once); generatorTable.go is the Go twin.

var p224GeneratorTable once[[p224ElementLength * 2]p224Table]

// p224GeneratorSelect sets p to n times the generator table entry i
// (Go: p.generatorTable()[i].Select(p, n)).
func p224GeneratorSelect(p mut[P224Point], i int, n uint8) {
	p224GeneratorTable.Do(func(table mut[[p224ElementLength * 2]p224Table]) {
		base := NewP224Point()
		base.SetGenerator()
		for i := 0; i < p224ElementLength*2; i++ {
			for j := 0; j < 15; j++ {
				pt := NewP224Point()
				if j == 0 {
					pt.Set(&*base)
				} else {
					pt.Add(&*table[i][j-1], &*base)
				}
				table[i][j] = pt
			}
			for k := 0; k < 4; k++ {
				prev := NewP224Point()
				prev.Set(&*base)
				base.Double(&*prev)
			}
		}
	})
	p224GeneratorTable.Get()[i].Select(p, n)
}

var p384GeneratorTable once[[p384ElementLength * 2]p384Table]

// p384GeneratorSelect sets p to n times the generator table entry i
// (Go: p.generatorTable()[i].Select(p, n)).
func p384GeneratorSelect(p mut[P384Point], i int, n uint8) {
	p384GeneratorTable.Do(func(table mut[[p384ElementLength * 2]p384Table]) {
		base := NewP384Point()
		base.SetGenerator()
		for i := 0; i < p384ElementLength*2; i++ {
			for j := 0; j < 15; j++ {
				pt := NewP384Point()
				if j == 0 {
					pt.Set(&*base)
				} else {
					pt.Add(&*table[i][j-1], &*base)
				}
				table[i][j] = pt
			}
			for k := 0; k < 4; k++ {
				prev := NewP384Point()
				prev.Set(&*base)
				base.Double(&*prev)
			}
		}
	})
	p384GeneratorTable.Get()[i].Select(p, n)
}

var p521GeneratorTable once[[p521ElementLength * 2]p521Table]

// p521GeneratorSelect sets p to n times the generator table entry i
// (Go: p.generatorTable()[i].Select(p, n)).
func p521GeneratorSelect(p mut[P521Point], i int, n uint8) {
	p521GeneratorTable.Do(func(table mut[[p521ElementLength * 2]p521Table]) {
		base := NewP521Point()
		base.SetGenerator()
		for i := 0; i < p521ElementLength*2; i++ {
			for j := 0; j < 15; j++ {
				pt := NewP521Point()
				if j == 0 {
					pt.Set(&*base)
				} else {
					pt.Add(&*table[i][j-1], &*base)
				}
				table[i][j] = pt
			}
			for k := 0; k < 4; k++ {
				prev := NewP521Point()
				prev.Set(&*base)
				base.Double(&*prev)
			}
		}
	})
	p521GeneratorTable.Get()[i].Select(p, n)
}

var p256GeneratorTables once[[43]p256AffineTable]

// p256GeneratorSelect sets p to n times the generator table entry i
// (Go: p256GeneratorTables[i].Select(p, n)).
func p256GeneratorSelect(p mut[p256AffinePoint], i int, n uint8) {
	p256GeneratorTables.Do(func(tables mut[[43]p256AffineTable]) {
		decodeP256GeneratorTables(tables)
	})
	p256GeneratorTables.Get()[i].Select(p, n)
}
