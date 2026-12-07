// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package big

import "math/bits"

// GBC (M73, docs/design/0070-math-big.md decision 4): in-place forms of
// the vector operations, for the calls where Go passes one slice as
// both the destination z and the source x (addVV(z, z, t)). GBC cannot
// lend one slice mutably and shared at once; each function reads z[i]
// before it writes z[i], in the order of the generic version, so the
// results are Go's.

// addVVip sets z = z + y and returns the carry.
func addVVip(z, y []Word) (c Word) {
	if len(y) != len(z) {
		panic("addVV len")
	}
	for i := range z {
		zi, cc := bits.Add(uint(z[i]), uint(y[i]), uint(c))
		z[i] = Word(zi)
		c = Word(cc)
	}
	return
}

// subVVip sets z = z - y and returns the borrow.
func subVVip(z, y []Word) (c Word) {
	if len(y) != len(z) {
		panic("subVV len")
	}
	for i := range z {
		zi, cc := bits.Sub(uint(z[i]), uint(y[i]), uint(c))
		z[i] = Word(zi)
		c = Word(cc)
	}
	return
}

// addVWip sets z = z + y and returns the carry.
func addVWip(z []Word, y Word) (c Word) {
	c = y
	for i := range z {
		zi, cc := bits.Add(uint(z[i]), uint(c), 0)
		z[i] = Word(zi)
		c = Word(cc)
		if c == 0 {
			return 0
		}
	}
	return c
}

// subVWip sets z = z - y and returns the borrow.
func subVWip(z []Word, y Word) (c Word) {
	c = y
	for i := range z {
		zi, cc := bits.Sub(uint(z[i]), uint(c), 0)
		z[i] = Word(zi)
		c = Word(cc)
		if c == 0 {
			return 0
		}
	}
	return c
}

// lshVUip sets z = z << s and returns the bits shifted out.
func lshVUip(z []Word, s uint) (c Word) {
	if s == 0 || len(z) == 0 {
		return
	}
	s &= _W - 1
	ŝ := _W - s
	ŝ &= _W - 1
	c = z[len(z)-1] >> ŝ
	for i := len(z) - 1; i > 0; i-- {
		z[i] = z[i]<<s | z[i-1]>>ŝ
	}
	z[0] = z[0] << s
	return
}

// rshVUip sets z = z >> s and returns the bits shifted out.
func rshVUip(z []Word, s uint) (c Word) {
	if s == 0 || len(z) == 0 {
		return
	}
	s &= _W - 1
	ŝ := _W - s
	ŝ &= _W - 1
	c = z[0] << ŝ
	for i := 1; i < len(z); i++ {
		z[i-1] = z[i-1]>>s | z[i]<<ŝ
	}
	z[len(z)-1] = z[len(z)-1] >> s
	return
}

// mulAddVWWip sets z = z*y + r and returns the carry.
func mulAddVWWip(z []Word, y, r Word) (c Word) {
	c = r
	for i := range z {
		c, z[i] = mulAddWWW_g(z[i], y, c)
	}
	return
}

// addMulVVWWip sets z = z + y*m + a and returns the carry.
func addMulVVWWip(z, y []Word, m, a Word) (c Word) {
	if len(y) != len(z) {
		panic("rshVU len")
	}
	c = a
	for i := range z {
		z1, z0 := mulAddWWW_g(y[i], m, z[i])
		lo, cc := bits.Add(uint(z0), uint(c), 0)
		c, z[i] = Word(cc), Word(lo)
		c += z1
	}
	return
}

// shiftDown moves buf[i:] to the front of buf and returns its length
// (GBC (M73): Go returns buf[i:], a sub-slice that would borrow buf).
func shiftDown(buf []byte, i int) int {
	n := len(buf) - i
	for j := 0; j < n; j++ {
		buf[j] = buf[i+j]
	}
	return n
}

// shiftDownWords moves z[i:] to the front of z (GBC (M73): Go's
// copy(z, z[i:]), two overlapping windows of one slice).
func shiftDownWords(z []Word, i int) {
	n := len(z) - i
	for j := 0; j < n; j++ {
		z[j] = z[i+j]
	}
}
