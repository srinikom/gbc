//go:build gbc

package main

// Split from fail/uninit.go (M53 T6): a reference variable declared
// without a value and never assigned. In Go input a local *T that is
// never assigned a borrow stays an owning pointer (nil), so nothing makes
// it a reference. One assigned a borrow on some paths is a reference in
// Go input since M60 (fail/declrefs.go, uninitOnePath).

import "fmt"

func main() {
	var r ref[int]
	fmt.Println(*r) // ERROR init "use of possibly uninitialized r"
}
