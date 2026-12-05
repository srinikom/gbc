package main

// //gbc:any T (M59, docs/design/0045-generic-and-map-borrows.md
// decision 9): the type parameter keeps the constraint any, so a zero
// value, a copy or a copy through a pointer of T is reported in the
// generic body. Without the directive each T here is inferred copyable
// and the program compiles. (The errors of gbcsyntax/fail/generics_gbc.go
// that Go can state.)

import "fmt"

//gbc:any T
func Zero[T any]() T {
	var z T
	return z // ERROR init "use of possibly uninitialized z (type parameter T may stand for a type with a destructor"
}

//gbc:any T
func Fill[T any](xs []T, v T) {
	for i := range xs {
		xs[i] = v // ERROR move "v is used after it was moved"
	}
}

//gbc:any T
func Swap[T any](a, b *T) {
	t := *a // ERROR move "cannot move out of *a, which is behind a reference (type parameter T may stand for a type with a destructor"
	*a = *b // ERROR move "cannot move out of *b, which is behind a reference"
	*b = t
}

// Stack's methods take its type parameter.
//
//gbc:any T
type Stack[T any] struct{ items []T }

func (s *Stack[T]) Top() T { return s.items[len(s.items)-1] } // ERROR move "cannot move out of s.items[_], which is behind a reference"

func main() {
	fmt.Println(Zero[int]())
	xs := []int{1, 2}
	Fill(xs, 3)
	a, b := 1, 2
	Swap(&a, &b)
	s := Stack[int]{items: xs}
	fmt.Println(s.Top())
}
