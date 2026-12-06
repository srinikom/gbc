// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package subtle

import "gbc/stdlib/gosrc/crypto/internal/fips140/alias"

// XORBytes sets dst[i] = x[i] ^ y[i] for all i < n = min(len(x), len(y)),
// returning n, the number of bytes written to dst.
//
// If dst does not have length at least n,
// XORBytes panics without writing anything to dst.
//
// dst and x or y may overlap exactly or not at all,
// otherwise XORBytes may panic.
func XORBytes(dst, x, y []byte) int {
	n := min(len(x), len(y))
	if n == 0 {
		return 0
	}
	if n > len(dst) {
		panic("subtle.XORBytes: dst too short")
	}
	if alias.InexactOverlap(dst[:n], x[:n]) || alias.InexactOverlap(dst[:n], y[:n]) {
		panic("subtle.XORBytes: invalid overlap")
	}
	xorBytes(dst[:n], x[:n], y[:n])
	return n
}

// XORBytesInPlace sets dst[i] ^= y[i] for all i < n = min(len(dst), len(y)),
// returning n: Go's XORBytes(dst, dst, y). It panics if y overlaps dst
// inexactly.
//
// GBC (M72, docs/design/0062-crypto-primitives.md decision 3): the
// library's in-place steps cannot lend one buffer as XORBytes's dst and
// x at once.
func XORBytesInPlace(dst, y []byte) int {
	n := min(len(dst), len(y))
	if n == 0 {
		return 0
	}
	if alias.InexactOverlap(dst[:n], y[:n]) {
		panic("subtle.XORBytes: invalid overlap")
	}
	dst = dst[:n]
	y = y[:n]
	for i := range dst {
		dst[i] ^= y[i]
	}
	return n
}
