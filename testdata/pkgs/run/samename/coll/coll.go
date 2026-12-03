// Package coll has a generic type and function instantiated with x/util.T
// and y/util.T: types of the same name, from packages of the same name.
package coll

// Box holds one value.
type Box[T any] struct{ V T }

// Wrap boxes v, through a closure.
func Wrap[T any](v T) Box[T] {
	mk := func(x T) Box[T] { return Box[T]{V: x} }
	return mk(v)
}
