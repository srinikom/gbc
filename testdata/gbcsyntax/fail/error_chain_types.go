//go:build gbc

package main

// The Unwrap protocol: func (e ref[T]) Unwrap() ref[error]
// (docs/design/0028-error-wrapping.md).

type A struct{ Err error }

func (a ref[A]) Error() string { return "a" }
func (a ref[A]) Unwrap() error { return nil } // ERROR type "Unwrap method of error type A must have the signature func (e ref[A]) Unwrap() ref[error]"

type B struct{ Err error }

func (b ref[B]) Error() string      { return "b" }
func (b mut[B]) Unwrap() ref[error] { return &b.Err } // ERROR type "Unwrap method of error type B must have the signature"

// not an error type: any Unwrap is fine
type C struct{ n int }

func (c ref[C]) Unwrap() int { return c.n }

func main() {}
