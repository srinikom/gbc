//go:build gbc

package main

// zeroable (docs/design/0072-translator-corpus-gaps-4.md decision 9
// (B)): a type argument without a zero value is rejected at the call,
// and a type parameter constrained by any still has no zero value
// (zeroable_copy.go: a zeroable one is not copyable).

type res struct{ n int }

func (r mut[res]) Drop() {}

type wrap struct{ r res }

func Zero[T zeroable]() T {
	var z T
	return z
}

func Inner[T any]() T {
	return Zero[T]() // ERROR type "T does not satisfy zeroable (type argument for T of Zero): it is not constrained to have a zero value"
}

func NoZero[T any]() []T {
	return make([]T, 1) // ERROR type "make([]T, n) needs zero values but element type T has none; start empty and append"
}

func main() {
	_ = Zero[res]() // ERROR type "res does not satisfy zeroable (type argument for T of Zero): res has no zero value"
	_ = Zero[wrap]() // ERROR type "wrap does not satisfy zeroable (type argument for T of Zero): wrap has no zero value"
}
