//go:build gbc

// Untyped constants in non-constant shifts (docs/design/0063-translator-corpus-gaps-2.md
// decision 2) take an integer context type; a float context or a
// constant that is not an integer stays rejected. (Go rejects these in
// Go input itself.)
package main

import "fmt"

func main() {
	k := 3
	var f float64 = 1 << k // ERROR type "cannot use 1 << k (type int) as type float64"
	g := 1.5 << k          // ERROR type "invalid operation: shifted operand 1.5 must be integer"
	var u uint8 = 1 << k   // accepted: uint8
	fmt.Println(f, g, u)
}
