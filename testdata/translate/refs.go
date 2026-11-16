package main

// Functions returning pointers and sub-slices into their slice parameters
// (M23, docs/design/0025-translator-lifetimes.md decision 3): elided
// signatures, narrowed to a named lifetime where a call site needs it.

import "fmt"

func last(xs []int) *int { return &xs[len(xs)-1] }

func tail(xs []int) []int { return xs[1:] }

func pick(a, b []int, first bool) []int {
	if first {
		return a[:1]
	}
	return a[1:]
}

func sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

func main() {
	xs := []int{1, 2, 3, 4}
	*last(xs) = 40
	p := last(xs)
	*p += 5
	fmt.Println(xs)

	t := tail(xs)
	fmt.Println(t, sum(tail(t)))

	a := []int{1, 2, 3}
	b := []int{10, 20}
	r := pick(a, b, false)
	b[0] = 99 // r borrows only a
	fmt.Println(r, b)
}
