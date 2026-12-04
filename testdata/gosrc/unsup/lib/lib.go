// Package lib is a dependency whose reachable Equal uses reflect (M50
// T9, TestUnsupportedReached): GBC rejects it with the call chain from
// main. ../twin is the same module with a gbc-tagged twin of Equal.
package lib

import "reflect"

// Equal reports whether a and b hold the same values.
func Equal(a, b []int) bool { return reflect.DeepEqual(a, b) }

// Sum adds xs.
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}
