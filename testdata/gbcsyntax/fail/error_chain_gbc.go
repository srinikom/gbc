//go:build gbc

package main

// Split from fail/error_chain.go (M53 T6). A function returning the
// borrowed result of errors.Unwrap: a Go function returning error cannot
// declare a borrowed (ref[error]) result. An Unwrap returning a local:
// in Go input the translator rejects it itself ("Unwrap must return a
// field of its receiver") before GBC's lifetime check.

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

func leak() ref[error] {
	e := fmt.Errorf("x: %w", ErrBase)
	return errors.Unwrap(&e) // ERROR lifetime "cannot return a reference to local variable e"
}

// an Unwrap result must come from the receiver
type D struct{ Err error }

func (d ref[D]) Error() string { return "d" }
func (d ref[D]) Unwrap() ref[error] {
	var other error
	return &other // ERROR lifetime "cannot return a reference to local variable other"
}

func main() {}
