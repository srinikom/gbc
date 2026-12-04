package main

import "fmt"

// Generics: ownership errors in generic code are reported at the
// definition, checked with type parameters that may have destructors
// (docs/design/0023-generics.md). Errors in generic code that Go input
// cannot reach (the translator makes such a T copyable, or the
// reference has no Go form):
// gbcsyntax/fail/generics_gbc.go.

type Res struct{ n int }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.n) }

//gbc:param x=own
func Dup[T any](x T) (T, T) {
	//gbc:move
	return x, x // ERROR move "use of moved value: x"
}

//gbc:param x=own
func Id[T any](x T) T { return x }

type Box[T any] struct{ v T }

// a move out of a slice element or a reference: //gbc:move keeps T any
// (without it the translator infers T copyable)
//
//gbc:param xs=own
func First[T any](xs []T) T {
	//gbc:move
	return xs[0] // ERROR move "cannot move out of element xs[_] of a slice or array (type parameter T"
}

func (b *Box[T]) Get() T {
	//gbc:move
	return b.v // ERROR move "behind a reference"
}

func main() {
	r := Res{1}
	//gbc:move
	_ = Id(r)
	_ = Id(r) // ERROR move "use of moved value: r"
	b := Box[Res]{Res{2}}
	p := &b
	//gbc:move
	c := b // ERROR borrow "cannot move out of b because it is borrowed"
	_, _ = p, c
}
