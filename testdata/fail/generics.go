package main

import "fmt"

// Generics: ownership errors in generic code are reported at the
// definition, checked with type parameters that may have destructors
// (docs/design/0023-generics.md).

type Res struct{ n int }

func (r mut[Res]) Drop() { fmt.Println("drop", r.n) }

func Dup[T any](x T) (T, T) { return x, x } // ERROR move "use of moved value: x"

func Zero[T any]() T {
	var z T
	return z // ERROR init "type parameter T may stand for a type with a destructor"
}

func First[T any](xs []T) T {
	return xs[0] // ERROR move "cannot move out of element xs[_] of a slice or array (type parameter T"
}

func Hold[T any](x T) ref[T] {
	return &x // ERROR lifetime "cannot return a reference to x"
}

func Alias[T any](x mut[T]) {
	r := &*x
	*x = *x // ERROR move "type parameter T may stand for a type with a destructor, which can be neither taken nor cloned" // ERROR borrow "cannot assign to *x because it is borrowed" // ERROR borrow "cannot move out of *x because it is borrowed"
	_ = r
}

func Id[T any](x T) T { return x }

type Box[T any] struct{ v T }

func (b ref[Box[T]]) Get() T { return b.v } // ERROR move "behind a reference"

func main() {
	r := Res{1}
	_ = Id(r)
	_ = Id(r) // ERROR move "use of moved value: r"
	b := Box[Res]{Res{2}}
	p := &b
	c := b // ERROR borrow "cannot move out of b because it is borrowed"
	_, _ = p, c
}
