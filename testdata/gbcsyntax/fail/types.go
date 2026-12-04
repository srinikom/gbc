//go:build gbc

package main

import "fmt"

type P struct{ X int }

func two() (int, int) { return 1, 2 }

func noret() int {
} // ERROR type "missing return"

func main() {
	fmt--              // ERROR type "use of package fmt without selector"
	len = 2            // ERROR unsupported "built-in len must be called directly"
	_ = 1 % fmt()      // ERROR type "use of package fmt without selector"
	var x int = "s"    // ERROR type "cannot use \"s\" (untyped string) as int value"
	y := undefinedName // ERROR type "undefined: undefinedName"
	p := P{}
	p.Z = 1                  // ERROR type "p.Z undefined"
	a := two()               // ERROR type "assignment mismatch"
	var u8 uint8 = 256       // ERROR type "overflows"
	z := 1 + "a"             // ERROR type "mismatched types"
	fmt.Printf("%d %d\n", 1) // ERROR type "format has 2 verbs but 1 arguments"
	n := len(5)              // ERROR type "invalid argument"
	_, _, _, _, _ = x, y, a, u8, z
	_ = n
	q := 1
	q.foo() // ERROR type "q.foo undefined"
	if q {  // ERROR type "non-boolean condition"
	}
	var s string = nil // ERROR type "cannot use nil (untyped nil) as string value"
	_ = s
	h := H{}
	h.Drop()    // ERROR type "Drop cannot be called explicitly"
	k := new(H) // ERROR type "has no zero value"
	_ = k
	two = nil // ERROR type "cannot assign to two (neither addressable nor a map index expression)"
}

type H struct{ N int }

func (h mut[H]) Drop() {}

type Bad int

func (b mut[Bad]) Drop() {} // ERROR unsupported "Drop methods are only supported on struct types"

func (p mut[P]) Call() {
	p.X(0) // ERROR type "cannot call non-function p.X"
}
