//go:build gbc

package main

// errors.As[T] (docs/design/0028-error-wrapping.md decision 5): T needs a
// zero value; it is used only in a two-value assignment. Borrows:
// error_as_borrow.go.

import (
	"errors"
	"os"
)

type Res struct{ fd int }

func (r mut[Res]) Drop()         {}
func (r ref[Res]) Error() string { return "res" }

func main() {
	var err error = &Res{fd: 1}
	r, ok := errors.As[Res](&err) // ERROR type "errors.As: Res has no zero value"
	_, _ = r, ok

	x := errors.As[*os.PathError](&err) // ERROR type "errors.As[T] returns (ref[T], bool)"
	_ = x
	if errors.As(err, nil) { // ERROR type "errors.As takes the target type as a type argument"
	}
}
