//go:build gbc

package main

// Split from fail/generic_method_values.go (M53 T6): an owning method
// value (&t.Len) moves its receiver. Go has no owning method value, and
// the translator rejects a method value used as one.

type Stack[T any] struct{ items []T }

func (s ref[Stack[T]]) Len() int { return len(s.items) }

func main() {
	t := Stack[string]{}
	own := &t.Len
	_ = t.Len() // ERROR move "use of moved value: t"
	_ = own()
}
