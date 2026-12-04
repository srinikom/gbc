//go:build gbc

package main

// Local type declarations (docs/design/0033-go-language-gaps.md decision
// 1): Go's scope rules; no generic local types; no methods.

// a local type is not visible outside its block
func outside() int {
	{
		type inner struct{ x int }
		_ = inner{1}
	}
	var v inner // ERROR type "undefined type: inner"
	return v.x
}

// methods cannot be declared on a local type (a method inside the
// function is a syntax error, as in Go)
func (p ref[point]) Norm() int { return p.x } // ERROR type "undefined type: point"

func usesPoint() int {
	type point struct{ x int }
	return point{3}.x
}

func generic() {
	type box[T any] struct{ v T } // ERROR type "generic type cannot be declared inside a function"
}

func twice() {
	type A int
	type A string // ERROR type "A redeclared in this block"
}

// a local type's scope starts at its declaration
func forward() {
	type a struct{ b *b } // ERROR type "undefined type: b"
	type b struct{ a *a }
}

func cyclic() {
	type c struct{ next c } // ERROR type "invalid recursive type c"
}

func main() {}
