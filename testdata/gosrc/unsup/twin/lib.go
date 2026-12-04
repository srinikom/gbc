// Package lib is ../lib with a gbc-tagged twin of Equal (M50 T9): the
// fork a program uses through a replace directive.
package lib

// Sum adds xs.
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}
