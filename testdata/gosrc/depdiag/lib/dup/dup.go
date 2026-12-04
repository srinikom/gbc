// Package dup returns one slice twice: only //gbc:clone at the return
// fixes it, which a hint cannot address.
package dup

// Both returns xs twice.
func Both(xs []int) ([]int, []int) { return xs, xs }
