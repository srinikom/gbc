//go:build gbc

package main

// Embedded basic types (M22, docs/design/0024-go-compat-gaps.md decision
// 5): type errors. The field is named after its type and promotes nothing.

import "fmt"

type A struct{ int }
type B struct{ int }

type AB struct {
	A
	B
}

type Twice struct {
	int
	int // ERROR type "duplicate field int"
}

type Clash struct {
	string
	string int // ERROR type "duplicate field string"
}

func main() {
	ab := AB{A{1}, B{2}}
	fmt.Println(ab.int) // ERROR type "ambiguous selector ab.int"
	a := A{int: 3}
	fmt.Println(a.int.x)       // ERROR type "a.int.x undefined"
	fmt.Println(A{integer: 1}) // ERROR type "unknown field integer"
}
