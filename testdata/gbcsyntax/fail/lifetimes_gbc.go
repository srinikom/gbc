//go:build gbc

package main

// Split from fail/lifetimes.go (M53 T6). A function returning a
// reference to a local or to an owned parameter: in Go input a *int
// result that borrows nothing is an owning pointer, so these are the
// translator's type errors, not lifetime errors. A reference variable
// declared without a value: a local *T declared before it is assigned is
// an owning pointer in Go input.

import "fmt"

type S struct{ V int }

func local() ref[int] {
	x := 1
	return &x // ERROR lifetime "cannot return a reference to local variable x"
}

func param(s S) ref[int] {
	return &s.V // ERROR lifetime "parameter s is owned by this function"
}

func boxed(b *S) ref[int] {
	return &b.V // ERROR lifetime "parameter b is owned by this function"
}

func good(s ref[S]) ref[int] { return &s.V }

func main() {
	s := S{1}
	var r2 ref[int]
	for i := 0; i < 2; i++ {
		if i == 1 {
			fmt.Println(*r2) // ERROR init "use of possibly uninitialized r2"
		}
		r2 = good(&s)
	}
}
