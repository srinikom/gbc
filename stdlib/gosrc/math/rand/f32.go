// Copyright 2026 The GBC Authors.

package rand

import "math"

// f32 rounds x to the nearest float32 value (ties to even), as Go's
// float32(x) conversion does; GBC has no float32. The float32 tables of
// exp.go and normal.go hold float32 values in float64s, and their
// rejection tests round each operation through f32, so
// ExpFloat64/NormFloat64 take Go's branches.
func f32(x float64) float64 {
	ax := math.Abs(x)
	if ax < 0x1p-126 {
		// float32 subnormals: multiples of 2^-149
		q := x * 0x1p149 // |q| < 2^23: exact
		n := math.Floor(q)
		if d := q - n; d > 0.5 || (d == 0.5 && int64(n)%2 != 0) {
			n++
		}
		return n / 0x1p149
	}
	if ax >= 0x1p128 || math.IsNaN(x) {
		return x
	}
	const drop = 52 - 23
	b := math.Float64bits(x)
	rem := b & (1<<drop - 1)
	b &^= 1<<drop - 1
	const half = 1 << (drop - 1)
	if rem > half || (rem == half && b&(1<<drop) != 0) {
		b += 1 << drop
	}
	return math.Float64frombits(b)
}
