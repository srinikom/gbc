//go:build gbc

package main

// Error identity (docs/design/0014-stdlib.md): only error values compare
// with each other; errors.Is takes borrows.

import "errors"

type Stringer interface{ String() string }

var ErrA = errors.New("a")

func main() {
	var s1, s2 Stringer
	_ = s1 == s2 // ERROR unsupported "only error values compare with each other"
	var a any
	_ = a == ErrA              // ERROR type "mismatched types any and error"
	_ = errors.As(ErrA, nil)   // ERROR type "errors.As takes the target type as a type argument"
	_ = errors.Is(ErrA, &ErrA) // ERROR type "cannot use ErrA (type error) as ref[error] value in argument to errors.Is"
}
