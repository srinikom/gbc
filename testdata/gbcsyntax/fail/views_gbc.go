//go:build gbc

package main

import "fmt"

// Split from fail/views.go (M53 T6): a view result of a function without
// a borrowed parameter. In Go input it is an owned slice ([]int), and the
// translator rejects storing a sub-slice in it (it suggests //gbc:clone)
// before GBC's lifetime checks run. (A view variable declared before it
// is assigned has a Go form since M60: fail/views.go, declaredView.) A local mutable view that is reassigned
// (m = mut(other[:])) is inferred as a shared view in Go input, so the
// writes through it are rejected first.

func local() view[int] {
	s := []int{1}
	return s[:] // ERROR lifetime "cannot return a reference to local variable s"
}

func reassignedViewKeepsSource() {
	s := []int{1, 2, 3}
	other := []int{4}
	m := mut(s[:])
	w := mut(m[1:])
	m = mut(other[:]) // ok: kills the loan on *m, w still borrows s
	m[0] = 0
	s = append(s, 1) // ERROR borrow "cannot assign to s because it is borrowed"
	w[0] = 1
}

func main() {}
