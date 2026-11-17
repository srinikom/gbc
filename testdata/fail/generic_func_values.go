package main

// Generic function values that are rejected
// (docs/design/0029-generic-function-values.md decisions 1 and 5).

import (
	"cmp"
	"fmt"
)

type Number interface{ ~int | ~float64 }

func Neg[T Number](x T) T { return -x }

func Pair[K comparable, V any](k K, v V) string { return fmt.Sprint(k, v) }

func Larger[T cmp.Ordered, a lifetime](x ref[T, a], y ref[T]) ref[T, a] {
	if *y > *x {
		return x
	}
	return x
}

func Get[T any](x ref[T]) ref[T] { return x }

func main() {
	l := Larger[int]         // ERROR unsupported "generic function Larger has lifetime parameters and cannot be used as a value"
	n := Neg[int, int]       // ERROR type "got 2 type arguments but Neg has 1 type parameters"
	p := Pair[string]        // ERROR type "got 1 type arguments but Pair has 2 type parameters"
	s := Neg[string]         // ERROR type "string does not satisfy Number"
	u := Neg[uint]           // ERROR type "uint does not satisfy Number"
	g := Get[int]            // an elided signature is fine
	var f func(int) string = Neg[int] // ERROR type "cannot use Neg[int]"
	_, _, _, _, _, _, _ = l, n, p, s, u, g, f
}
