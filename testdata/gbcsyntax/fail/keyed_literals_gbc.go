//go:build gbc

package main

// Split from fail/keyed_literals.go (M53 T6): Go's index rules for keyed
// array and slice literals (docs/design/0033-go-language-gaps.md
// decision 2), checked by GBC's type checker. go/types reports them
// first for Go input.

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

func main() {}
