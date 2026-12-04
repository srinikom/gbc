//go:build gbc

package main

// errors.As[T] borrows err (docs/design/0028-error-wrapping.md decision 5).

import (
	"errors"
	"fmt"
	"os"
)

func use(p ref[os.PathError]) {}

func leak() ref[os.PathError] {
	err := fmt.Errorf("x: %w", errors.New("y"))
	pe, _ := errors.As[*os.PathError](&err)
	return pe // ERROR lifetime "cannot return a reference to local variable err"
}

func main() {
	var err error = fmt.Errorf("x: %w", errors.New("y"))
	pe, _ := errors.As[*os.PathError](&err)
	err = nil // ERROR borrow "cannot assign to err because it is borrowed"
	use(pe)

	pe2, _ := errors.As[*os.PathError](&err)
	moved := err // ERROR borrow "cannot move out of err because it is borrowed"
	use(pe2)
	_ = moved
}
