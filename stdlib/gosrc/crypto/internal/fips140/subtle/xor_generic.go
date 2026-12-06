// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package subtle

// xorBytes sets dst[i] = x[i] ^ y[i] for i < len(dst).
//
// GBC (M72): Go's generic version reinterprets the slices as words
// through package unsafe; this is the same loop over bytes (gcc
// vectorizes it), with x and y no shorter than dst.
func xorBytes(dst, x, y []byte) {
	x = x[:len(dst)] // remove bounds check in loop
	y = y[:len(dst)] // remove bounds check in loop
	for i := range dst {
		dst[i] = x[i] ^ y[i]
	}
}
