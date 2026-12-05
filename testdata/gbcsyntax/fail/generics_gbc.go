//go:build gbc

package main

// Split from fail/generics.go (M53 T6). Zero's error is Go since M59
// (//gbc:any T, testdata/fail/generic_any.go). Hold stays: a returned &x
// of a parameter is a box in Go input. Alias stays: its reborrow r :=
// &*x of a pointer parameter, kept while *x is assigned, is not what the
// translator writes for Go.

type Box[T any] struct{ v T }

func Hold[T any](x T) ref[T] {
	return &x // ERROR lifetime "cannot return a reference to x"
}

func Alias[T any](x mut[T]) {
	r := &*x
	*x = *x // ERROR move "type parameter T may stand for a type with a destructor, which can be neither taken nor cloned" // ERROR borrow "cannot assign to *x because it is borrowed" // ERROR borrow "cannot move out of *x because it is borrowed"
	_ = r
}

func main() {}
