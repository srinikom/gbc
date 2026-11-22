package main

// Range over functions (docs/design/0034-iterators.md): the iteration
// variables an iterator allows, deferred calls in the body that would
// outlive the body's variables, results without zero values, iter.Pull.

import (
	"fmt"
	"iter"
)

type Res struct{ name string }

func (r mut[Res]) Drop() {}

func one(yield func(int) bool) {}

func none(yield func() bool) {}

func vars() {
	for a, b := range one { // ERROR type "range over one permits only one iteration variable"
		fmt.Println(a, b)
	}
	for a := range none { // ERROR type "range over none permits no iteration variables"
		fmt.Println(a)
	}
}

func deferBodyVar() {
	for x := range one {
		defer func() { fmt.Println(x) }() // ERROR unsupported "cannot use x, a variable of the loop body"
	}
}

func deferVariadic(xs []int) {
	for range one {
		defer fmt.Println(xs...) // ERROR unsupported "a call with a ... argument is not supported"
	}
}

func computed() Res {
	for range one {
		return Res{name: "r"} // ERROR unsupported "return of a Res computed in the body of a range-over-func loop is not supported"
	}
	return Res{name: "end"}
}

func pull(seq iter.Seq[int]) {
	next, stop := iter.Pull(seq) // ERROR unsupported "iter.Pull is not supported (package iter provides the types Seq and Seq2"
	_, _ = next, stop
}

func pullType(p iter.Pull[int]) {} // ERROR unsupported "iter.Pull is not supported"

func main() {}
