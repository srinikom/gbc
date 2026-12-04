//go:build gbc

package main

// Constraints that refer to type parameters (docs/design/0026-borrowing-
// generics.md decisions 5 and 6): unsatisfied substituted constraints,
// failed core-type inference, operations the substituted constraint does
// not allow, and generic callers checked by implication.

import "fmt"

type Number interface{ ~int | ~float64 }

func Sum[S ~[]E, E Number](s S) E {
	var t E
	for i := range s {
		t += s[i]
	}
	return t
}

type Lesser[T any] interface{ Less(o ref[T]) bool }

func Min[T Lesser[T]](a, b ref[T]) ref[T] {
	if b.Less(a) {
		return b
	}
	return a
}

func Empty[S ~[]E, E any]() S {
	var s S
	return s
}

func Add[S ~[]E, E any](s S) E {
	return s[0] + s[1] // ERROR type "operator + not defined"
}

func Call[S ~[]E, E any](s S) {
	s.Len() // ERROR type "Len"
}

func Wrap[S ~[]E, E any](s S) E {
	return Sum(s) // ERROR type "does not satisfy Number"
}

type P struct{ x int }

func main() {
	_ = Sum[[]int, float64]([]int{1}) // ERROR type "[]int does not satisfy ~[]E"
	_ = Sum([]string{"a"}) // ERROR type "string does not satisfy Number"
	_ = Sum(5) // ERROR type "cannot infer E"
	a, b := P{1}, P{2}
	_ = Min(&a, &b) // ERROR type "P does not satisfy Lesser[T]"
	_ = Empty() // ERROR type "cannot infer S"
	fmt.Println(Sum([]int{1, 2}))
}
