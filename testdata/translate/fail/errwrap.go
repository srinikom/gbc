package main

import (
	"errors"
	"fmt"
	"os"
)

type Wrapped struct{ err error }

func (w *Wrapped) Error() string { return "wrapped" }
func (w *Wrapped) Unwrap() error {
	return errors.New("fresh") // CANNOT "Unwrap must return a field of its receiver"
}

func main() {
	err := fmt.Errorf("x: %w", &Wrapped{})

	var pe *os.PathError
	fmt.Println("between")
	if errors.As(err, &pe) { // CANNOT "the target is not declared by the statement just before"
		fmt.Println(pe.Path)
	}

	var pe2 *os.PathError
	if len(os.Args) > 0 && errors.As(err, &pe2) { // CANNOT "it is used inside a larger expression"
		fmt.Println(pe2.Path)
	}

	pe3 := &os.PathError{Op: "x"}
	if errors.As(err, &pe3) { // CANNOT "target has an initial value and is used where the call may have failed"
	}
	fmt.Println(pe3.Op)

	var pe4 *os.PathError
	targets := []any{&pe4}
	fmt.Println(errors.As(err, targets[0])) // CANNOT "errors.As with a target of interface type any is not supported"
}
