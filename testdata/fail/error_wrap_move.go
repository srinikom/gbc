package main

// The %w operand of fmt.Errorf moves into the new error
// (docs/design/0028-error-wrapping.md).

import (
	"errors"
	"fmt"
)

func use(e ref[error]) {}

func main() {
	d := errors.New("d")
	w := fmt.Errorf("x: %w", d)
	use(&d) // ERROR move "use of moved value: d"
	use(&w)
	var e error = errors.New("e")
	for i := 0; i < 2; i++ {
		w = fmt.Errorf("loop: %w", e) // ERROR move "use of moved value: e"
	}
	use(&w)
}
