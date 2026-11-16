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
	if errors.As(err, &pe2) && true { // CANNOT "it is used inside a larger expression"
		fmt.Println(pe2.Path)
	}

	var pe3 *os.PathError
	if errors.As(err, &pe3) { // CANNOT "target is used outside the if body"
	}
	fmt.Println(pe3 == nil)

	var pe4 *os.PathError
	targets := []any{&pe4}
	fmt.Println(errors.As(err, targets[0])) // CANNOT "the target is not &variable"
}
