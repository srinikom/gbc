package main

// An Unwrap method returns a borrow of its receiver in GBC (docs/design/
// 0028-error-wrapping.md decision 2; 0072 decision 7i accepts a
// borrowing assertion on a receiver field): a field of another value
// is still rejected.

import (
	"errors"
	"fmt"
)

var root = &wrapErr{err: errors.New("root")}

type wrapErr struct{ err error }

func (w *wrapErr) Error() string { return "wrap" }

func (w *wrapErr) Unwrap() error {
	return root.err // ERROR translate "Unwrap must return a field of its receiver"
}

func main() {
	fmt.Println(errors.Is(&wrapErr{}, root.err))
}
