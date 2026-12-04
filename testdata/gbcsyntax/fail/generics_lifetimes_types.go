//go:build gbc

package main

import "fmt"

// Lifetime parameters on generic declarations: declaration and
// instantiation errors (docs/design/0026-borrowing-generics.md
// decisions 1-3).

type Iter[T any, a lifetime] struct {
	s view[T, a]
	i int
}

type Bad[a lifetime, T any] struct{ s view[T, a] } // ERROR type "lifetime parameters must follow type parameters"

func Early[a lifetime, T any](x ref[T, a]) ref[T, a] { return x } // ERROR type "lifetime parameters must follow type parameters"

type Dup[T any, T2 any, T lifetime] struct{ s view[T2, T] } // ERROR type "T redeclared"

func tooMany[a lifetime](it ref[Iter[int, a, a]]) {} // ERROR type "Iter has 1 lifetime parameter(s), got 2"

func undeclared(it ref[Iter[int, b]]) {} // ERROR type "undefined lifetime b"

func (it mut[Iter[T, a, b]]) Bad2() {} // ERROR type "receiver has 3 type parameter(s), Iter has 1"

func main() {
	xs := []int{1}
	var held Iter[ref[int]] // ERROR type "type arguments must be owned types"
	it := Iter[view[int]]{s: xs[:]} // ERROR type "type arguments must be owned types"
	fmt.Println(it.i, held.i)
}
