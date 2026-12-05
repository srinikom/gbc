package main

// Regression: &S{...} of a borrowing struct made a box holding borrowed
// data whose loans the borrow checker did not track, so the data could be
// freed while the box still used it (heap use-after-free under ASan).
// Borrowing structs cannot be stored in boxes (docs/design/0008). In Go
// input the translator infers that It and Gen borrow (a sub-slice is
// stored in them). Since M68 (docs/design/0052 decision 3) a local
// x := &S{...} holds a value, whose loan the checker tracks, so freeing
// the data while it is used is rejected by the borrow checker; a box that
// escapes is still rejected by the translator
// (testdata/translate/fail/borrowing.go, generic_borrows_storage.go).

import "fmt"

type It struct{ s []int }

type Gen[T any] struct{ s []T }

func main() {
	zs := []int{1, 2, 3}
	b := &It{s: zs[:]}
	g := &Gen[int]{s: zs[:]}
	zs = append(zs, 5, 6, 7, 8) // ERROR borrow "cannot assign to zs because it is borrowed"
	fmt.Println(b.s[0], g.s[0])
}
