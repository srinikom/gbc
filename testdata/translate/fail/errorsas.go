// errors.As shapes that stay rejected (0043 decision 5).
package main

import (
	"errors"
	"fmt"
)

type pathErr struct{ Path string }

func (e *pathErr) Error() string { return e.Path }

// an initialized target used where the call may have failed: Go keeps
// the initial value, GBC's target is then a zero value
func initialized(err error) string {
	pe := &pathErr{Path: "default"}
	if !errors.As(err, &pe) { // CANNOT "target has an initial value and is used where the call may have failed"
		return pe.Path
	}
	return "ok"
}

// a target of interface type forwarded (pkg/errors's As)
func As(err error, target any) bool {
	return errors.As(err, target) // CANNOT "errors.As with a target of interface type any is not supported"
}

// the call inside another expression
func nested(err error) {
	var pe *pathErr
	fmt.Println(errors.As(err, &pe)) // CANNOT "it is used inside a larger expression"
}

// the call not first in the condition
func notFirst(err error, n int) bool {
	var pe *pathErr
	if n > 0 && errors.As(err, &pe) { // CANNOT "it is used inside a larger expression"
		return pe.Path != ""
	}
	return false
}

func main() {
	err := fmt.Errorf("w: %w", &pathErr{"p"})
	fmt.Println(initialized(err), As(err, nil), notFirst(err, 1))
	nested(err)
}
