package main

// Regression: &S{...} of a borrowing struct made a box holding borrowed
// data whose loans the borrow checker did not track, so the data could be
// freed while the box still used it (heap use-after-free under ASan).
// Borrowing structs cannot be stored in boxes (docs/design/0008).

import "fmt"

type It[a lifetime] struct{ s view[int, a] }

type Gen[T any, a lifetime] struct{ s view[T, a] }

func main() {
	zs := []int{1, 2, 3}
	b := &It{s: zs[:]} // ERROR unsupported "cannot be stored in a box"
	g := &Gen[int]{s: zs[:]} // ERROR unsupported "cannot be stored in a box"
	zs = append(zs, 5, 6, 7, 8)
	fmt.Println(b.s[0], g.s[0])
}
