//go:build gbc

package main

// Split from fail/lifetimes.go (M53 T6). A function returning a
// reference to a local or to an owned parameter: in Go input a *int
// result that borrows nothing is an owning pointer, so these are the
// translator's type errors, not lifetime errors. (A reference variable
// declared without a value has a Go form since M60: fail/lifetimes.go.)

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

func main() {
	fmt.Println(S{1}.V)
}
