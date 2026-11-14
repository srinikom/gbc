package main

// Only sentinel errors (initialized by errors.New/fmt.Errorf) may be used
// by value; other error globals must be borrowed (docs/design/0014-stdlib.md).

import "errors"

type E struct{}

func (e ref[E]) Error() string { return "e" }

var ErrA = errors.New("a")
var ErrBox error = &E{}

func get() error {
	return ErrBox // ERROR move "cannot move out of package-level variable ErrBox"
}

func main() {
	ErrA = errors.New("b") // ERROR mutability "package-level variables are read-only after initialization"
	x := ErrA              // a sentinel: a copy
	_ = x
	_ = get()
}
