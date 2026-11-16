package main

// Unwrap results borrow the error they came from
// (docs/design/0028-error-wrapping.md).

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

type Q struct{ Err error }

func (q ref[Q]) Error() string      { return "q" }
func (q ref[Q]) Unwrap() ref[error] { return &q.Err }

func use(e ref[error]) {}

func leak() ref[error] {
	e := fmt.Errorf("x: %w", ErrBase)
	return errors.Unwrap(&e) // ERROR lifetime "cannot return a reference to local variable e"
}

// an Unwrap result must come from the receiver
type D struct{ Err error }

func (d ref[D]) Error() string { return "d" }
func (d ref[D]) Unwrap() ref[error] {
	var other error
	return &other // ERROR lifetime "cannot return a reference to local variable other"
}

func main() {
	e := fmt.Errorf("x: %w", ErrBase)
	r := errors.Unwrap(&e)
	e = nil // ERROR borrow "cannot assign to e because it is borrowed"
	use(r)

	var q error = &Q{Err: errors.New("inner")}
	inner := errors.Unwrap(&q)
	q = nil // ERROR borrow "cannot assign to q because it is borrowed"
	use(inner)
}
