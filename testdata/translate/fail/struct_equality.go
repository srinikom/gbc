// Struct equality (docs/design/0063-translator-corpus-gaps-2.md decision
// 6) covers structs and arrays of booleans, numbers and strings: Go
// compares pointer and interface fields by identity, which GBC has no
// form of (a pointer field is an owned box), so such comparisons are
// rejected, naming the field.
package main

import "fmt"

type node struct{ v int }

type ref struct {
	name string
	n    *node
}

type tagged struct {
	id  int
	val any
}

func main() {
	a := ref{name: "a", n: &node{1}}
	b := ref{name: "a", n: &node{1}}
	fmt.Println(a == b) // CANNOT "invalid operation: a == b (type ref is not comparable: field n has type *node)"
	x := [2]tagged{{1, 2}, {2, 3}}
	y := [2]tagged{{1, 2}, {2, 3}}
	fmt.Println(x != y) // CANNOT "invalid operation: x != y (type [2]tagged is not comparable: element type tagged: field val has type any)"
}
