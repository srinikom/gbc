// gocompat
package main

// An errors.As forwarder in another package (docs/design/0072-
// translator-corpus-gaps-4.md decision 10 (A), M94 T16): perrors.As
// (pkg/errors' As) becomes generic, and its callers' As(err, &target)
// are rewritten as errors.As's are (a pointer target's type argument
// is the pointed-to type); a failing match reports false.

import (
	"errors"
	"fmt"
	"io/fs"

	"example.com/errforward/perrors"
)

func find(err error) {
	var pe *fs.PathError
	if perrors.As(err, &pe) {
		fmt.Println(true, pe.Path)
	} else {
		fmt.Println(false)
	}
}

func code(err error) int {
	var c *perrors.Code
	ok := perrors.As(err, &c)
	if !ok {
		return -1
	}
	return c.N
}

func main() {
	err := fmt.Errorf("wrap: %w", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist})
	find(err)
	find(errors.New("plain"))
	fmt.Println(code(fmt.Errorf("a: %w", fmt.Errorf("b: %w", &perrors.Code{N: 7}))), code(err))
}
