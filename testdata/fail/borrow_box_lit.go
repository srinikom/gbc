package main

// Regression: &S{...} of a borrowing struct made a box holding borrowed
// data whose loans the borrow checker did not track, so the data could be
// freed while the box still used it (heap use-after-free under ASan).
// Borrowing structs cannot be stored in boxes (docs/design/0008). In Go
// input the translator infers that It and Gen borrow (a sub-slice is
// stored in them) and rejects the box itself.

import "fmt"

type It struct{ s []int }

type Gen[T any] struct{ s []T }

func main() {
	zs := []int{1, 2, 3}
	b := &It{s: zs[:]}       // ERROR translate "cannot be stored in a box"
	g := &Gen[int]{s: zs[:]} // ERROR translate "cannot be stored in a box"
	zs = append(zs, 5, 6, 7, 8)
	fmt.Println(b.s[0], g.s[0])
}
