package main

// Keyed array and slice literals (docs/design/0033-go-language-gaps.md
// decision 2): Go's index rules; gaps need a zero value.

import "fmt"

func indexes(n int) {
	a := [2]int{0: 1, 0: 2}      // ERROR type "duplicate index 0 in array or slice literal"
	b := []int{1: 1, 0: 0, 1}    // ERROR type "duplicate index 1 in array or slice literal"
	c := []int{n: 1}             // ERROR type "index n must be a non-negative integer constant"
	d := []int{-1: 1}            // ERROR type "index -1 must be a non-negative integer constant"
	e := []int{"x": 1}           // ERROR type "index \"x\" must be a non-negative integer constant"
	g := [2]int{1: 1, 2}         // ERROR type "array index 2 out of bounds [0:2]"
	h := []int{1.5: 1}           // ERROR type "index 1.5 must be a non-negative integer constant"
	fmt.Println(a, b, c, d, e, g, h)
}

// element types without a zero value cannot leave gaps: a struct with a
// destructor, an unconstrained type parameter
type Res struct{ name string }

func (r mut[Res]) Drop() {}

func gaps() {
	rs := [3]Res{1: {"b"}}            // ERROR type "element type Res has no zero value; give every index"
	more := []Res{2: {"c"}, 0: {"a"}} // ERROR type "element type Res has no zero value; give every index"
	all := [2]Res{1: {"b"}, 0: {"a"}} // every index given: accepted
	_, _, _ = rs, more, all
}

func generic[T any](x T) []T {
	return []T{1: x} // ERROR type "element type T has no zero value; give every index"
}

func main() {
	generic(1)
}
