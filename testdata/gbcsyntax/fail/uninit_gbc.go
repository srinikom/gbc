//go:build gbc

package main

// Split from fail/uninit.go (M53 T6): a reference variable declared
// without a value. In Go input a local *T declared before it is assigned
// is an owning pointer (nil until assigned), and a borrow (&x) cannot be
// assigned to it later.

import "fmt"

func main() {
	var r ref[int]
	fmt.Println(*r) // ERROR init "use of possibly uninitialized r"
	var q ref[int]
	x := 1
	if x > 0 {
		q = &x
	}
	fmt.Println(*q) // ERROR init "use of possibly uninitialized q"
}
