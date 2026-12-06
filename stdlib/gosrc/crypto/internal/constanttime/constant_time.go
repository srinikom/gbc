// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package constanttime

// The functions in this package are compiler intrinsics for constant-time
// operations. They are exposed by crypto/subtle and used directly by the
// FIPS 140-3 module.

// GBC (M72): Go's compiler turns boolToUint8 into a flag-setting
// instruction (SETcc/CMOV); GBC has no such intrinsic, so each function
// computes its 0 or 1 with arithmetic and shifts only, no comparison and
// no branch, in the Go source and in the C GBC emits for it
// (docs/design/0062-crypto-primitives.md, "Constant time";
// TestConstantTimeNoBranches checks the machine code). The results are
// Go's for every input.

// Select returns x if v == 1 and y if v == 0.
// Its behavior is undefined if v takes any other value.
func Select(v, x, y int) int {
	// ConstantTimeSelect returns x if v != 0 and y if v == 0.
	v = nonZero(uint64(v))
	return ^(v-1)&x | (v-1)&y
}

// ByteEq returns 1 if x == y and 0 otherwise.
func ByteEq(x, y uint8) int {
	return 1 - nonZero(uint64(x^y))
}

// Eq returns 1 if x == y and 0 otherwise.
func Eq(x, y int32) int {
	return 1 - nonZero(uint64(uint32(x^y)))
}

// LessOrEq returns 1 if x <= y and 0 otherwise.
// Its behavior is undefined if x or y are negative or > 2**31 - 1.
func LessOrEq(x, y int) int {
	return 1 - less(y, x)
}

// nonZero returns 1 if z != 0 and 0 otherwise: z | -z has its top bit
// set exactly when z is not zero.
func nonZero(z uint64) int {
	return int((z | -z) >> 63)
}

// less returns 1 if x < y (signed) and 0 otherwise (Hacker's Delight
// 2-12: the sign of x - y, corrected when the subtraction overflows).
func less(x, y int) int {
	ux, uy := uint64(x), uint64(y)
	d := ux - uy
	return int((d ^ ((ux ^ uy) & (d ^ ux))) >> 63)
}
