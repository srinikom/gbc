// Package cmp: GBC standard library (docs/design/0014-stdlib.md,
// docs/design/0023-generics.md). Ordered lists the integer types,
// float32, float64 and string (GBC has no uintptr). The parameters are
// pinned own: an Ordered value is copied, as in Go.
package cmp

// Ordered is a constraint that permits any ordered type: any type that
// supports the operators < <= >= >.
type Ordered interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64 |
		~string
}

// Less reports whether x is less than y. A NaN is considered less than
// any non-NaN, and -0.0 is not less than (is equal to) 0.0.
//
//gbc:param x=own y=own
func Less[T Ordered](x, y T) bool {
	return (x != x && y == y) || x < y
}

// Compare returns -1 if x is less than y, 0 if x equals y, +1 if x is
// greater than y. A NaN is considered less than any non-NaN, a NaN is
// considered equal to a NaN, and -0.0 is equal to 0.0.
//
//gbc:param x=own y=own
func Compare[T Ordered](x, y T) int {
	xNaN := x != x
	yNaN := y != y
	if xNaN {
		if yNaN {
			return 0
		}
		return -1
	}
	if yNaN {
		return +1
	}
	if x < y {
		return -1
	}
	if x > y {
		return +1
	}
	return 0
}
