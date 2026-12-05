//go:build gbc

package main

// Borrow checking of generic borrowing code (docs/design/0026-borrowing-
// generics.md decision 4): lifetime errors are reported once, at the
// generic definition, however many instances there are. Since M59 the
// source written while an instance borrows it is Go
// (testdata/fail/generic_borrows.go); Reset and Pick are callee-side
// lifetime checks the translator never produces from Go (it rejects
// Pick's body itself, translate/fail/generic_borrows_bad.go), and keep
// is a borrowing struct declared before it is assigned (M60).

import "fmt"

type Iter[T any, a lifetime] struct {
	s view[T, a]
	i int
}

func (it mut[Iter[T, a]]) Reset(s view[T]) {
	it.s = s // ERROR lifetime "a"
	it.i = 0
}

func Pick[T any, a lifetime](x ref[T, a], y ref[T]) ref[T, a] {
	return y // ERROR lifetime "a"
}

func main() {
	n, m := 1, 2
	fmt.Println(*Pick(&n, &m))
	s1, s2 := "a", "b"
	fmt.Println(*Pick(&s1, &s2))

	var keep Iter[int]
	{
		xs := []int{1, 2}
		keep = Iter[int]{s: xs[:]} // ERROR lifetime "xs does not live long enough"
	}
	fmt.Println(keep.i)

	ws := []string{"w"}
	other := Iter[string]{s: ws[:]} // a second instance: errors are not repeated
	fmt.Println(other.i)
}
