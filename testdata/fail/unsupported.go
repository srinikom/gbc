package main

import (
	"os"     // ERROR unsupported "import \"os\" is not supported"
	"unsafe" // ERROR unsupported "package unsafe is not supported"
)

var global int // ERROR unsupported "package-level variables are not supported"

type I interface{ ~int } // ERROR unsupported "interface type elements other than methods"

type G[T any] struct{ v T } // ERROR unsupported "only lifetime parameters"

type Holder struct {
	r ref[int] // ERROR unsupported "cannot be stored in a struct field"
}

func (h *Holder) M() {} // ERROR type "pointer receiver"

func main() {
	go println()           // ERROR unsupported "go statement with println is not supported"
	var m map[int]ref[int] // ERROR unsupported "cannot be stored in a map"
	f := func() {}
	var c chan ref[int] // ERROR unsupported "cannot be stored in a channel"
	for i := 0; i < 2; i++ {
		defer println(i) // ERROR unsupported "defer inside a loop"
	}
	xs := []int{1, 2, 3}
	ys := xs[1:2:3]     // ERROR unsupported "3-index slices are not supported"
	var refs []ref[int] // ERROR unsupported "cannot be stored in a slice or array"
L: // ERROR unsupported "labeled statement"
	for {
		break L
	}
	_, _, _, _, _ = m, f, c, ys, refs
}
