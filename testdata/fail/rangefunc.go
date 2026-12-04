package main

// Range over functions (docs/design/0034-iterators.md): deferred calls in
// the body that would outlive the body's variables, results without zero
// values, iter.Pull. The number of iteration variables an iterator allows
// (a rule Go enforces itself): gbcsyntax/fail/rangefunc_gbc.go.

import (
	"fmt"
	"iter"
)

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() {}

func one(yield func(int) bool) {}

func show(xs ...int) { fmt.Println(xs) }

func deferBodyVar() {
	for x := range one {
		defer func() { fmt.Println(x) }() // ERROR unsupported "cannot use x, a variable of the loop body"
	}
}

func deferVariadic(xs []int) {
	for range one {
		defer show(xs...) // ERROR unsupported "a call with a ... argument is not supported"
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

func main() {}
