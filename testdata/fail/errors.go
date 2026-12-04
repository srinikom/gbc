package main

// Only sentinel errors (initialized by errors.New/fmt.Errorf) may be used
// by value; other error globals must be borrowed (docs/design/0014-stdlib.md).
// Assigning a package-level variable: errors_global.go.

import "errors"

type E struct{}

func (e *E) Error() string { return "e" }

var ErrA = errors.New("a")
var ErrBox error = &E{}

func get() error {
	//gbc:move
	return ErrBox // ERROR move "cannot move out of package-level variable ErrBox"
}

func main() {
	x := ErrA // a sentinel: a copy
	_ = x
	_ = get()
}
