//go:build gbc

package main

import "fmt"

// Split from fail/views.go (M53 T6): a view result of a function without
// a borrowed parameter, and a view variable declared before it is
// assigned. In Go input both are owned slices ([]int), and the translator
// rejects storing a sub-slice in them (it suggests //gbc:clone) before
// GBC's lifetime checks run. A local mutable view that is reassigned
// (m = mut(other[:])) is inferred as a shared view in Go input, so the
// writes through it are rejected first.

func local() view[int] {
	s := []int{1}
	return s[:] // ERROR lifetime "cannot return a reference to local variable s"
}

func outlives() {
	var w view[int]
	{
		t := []int{1}
		w = t[:] // ERROR lifetime "t does not live long enough"
	}
	fmt.Println(w)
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
