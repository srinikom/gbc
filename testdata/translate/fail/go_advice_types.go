// The checker's type advice names GBC syntax (clone(...)); Go input
// gets the Go-side fix instead: a //gbc:param pin or a //gbc:clone
// directive (M53 T8 finding). The owning method value case (c.Inc
// stored in a struct) translates since M57: method_value_pointer.go.
package main

import (
	"errors"
	"fmt"
)

func wrap(err error) error {
	return fmt.Errorf("wrap: %w", err) // CANNOT "%w needs an owned error (pin err owned with //gbc:param err=own on wrap)"
}

func main() {
	fmt.Println(wrap(errors.New("e")))
	s := []int{1, 2, 3}
	v := s[1:]
	v = append(v, 1) // CANNOT "cannot append to a view: v borrows a fixed window of a slice; append to the owning slice, or copy it first (//gbc:clone on the statement that makes it)"
	fmt.Println(v)
}
