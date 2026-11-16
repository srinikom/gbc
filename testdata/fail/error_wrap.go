package main

// fmt.Errorf with %w (docs/design/0028-error-wrapping.md): one wrapped
// error, owned and moved in; no errors.Join.

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

func mk() error { return errors.New("made") }

var ErrOK = fmt.Errorf("ok: %w", ErrBase)
var ErrBad = fmt.Errorf("bad: %w", mk()) // ERROR send "can wrap with %w only errors.New/fmt.Errorf values or package-level errors"

func use(e ref[error]) {}

func main() {
	a := errors.New("a")
	b := errors.New("b")
	_ = fmt.Errorf("%w and %w", a, b) // ERROR unsupported "fmt.Errorf with more than one %w"
	_ = errors.Join(a, b)             // ERROR unsupported "errors.Join is not supported"
	c := errors.New("c")
	_ = fmt.Errorf("x: %w", &c) // ERROR type "%w needs an owned error"
	e := errors.New("e")
	fmt.Printf("%w\n", e) // ERROR type "only fmt.Errorf wraps errors"
	_ = fmt.Errorf("x: %w", 42) // ERROR type "cannot use 42"
	use(&ErrOK)
}
