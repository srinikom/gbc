package main

// Unwrap results borrow the error they came from
// (docs/design/0028-error-wrapping.md). Returning one, and an Unwrap
// that does not return a field of its receiver:
// gbcsyntax/fail/error_chain_gbc.go.

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

type Q struct{ Err error }

func (q *Q) Error() string { return "q" }
func (q *Q) Unwrap() error { return q.Err }

func use(e error) {}

func main() {
	e := fmt.Errorf("x: %w", ErrBase)
	r := errors.Unwrap(e)
	e = nil // ERROR borrow "cannot assign to e because it is borrowed"
	use(r)

	var q error = &Q{Err: errors.New("inner")}
	inner := errors.Unwrap(q)
	q = nil // ERROR borrow "cannot assign to q because it is borrowed"
	use(inner)
}
