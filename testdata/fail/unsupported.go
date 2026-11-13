package main

import (
	"os" // ERROR unsupported "import \"os\" is not supported"
	"unsafe" // ERROR unsupported "package unsafe is not supported"
)

var global int // ERROR unsupported "package-level variables are not supported"

type I interface{ M() } // ERROR unsupported "interface type"

type G[T any] struct{ v T } // ERROR unsupported "generic type declaration"

type Holder struct {
	r ref[int] // ERROR unsupported "reference types (ref/mut) cannot be stored in a struct field"
}

func (h *Holder) M() {} // ERROR type "pointer receiver"

func main() {
	go main()         // ERROR unsupported "goroutines are not supported"
	m := map[int]int{} // ERROR unsupported "map type"
	f := func() {}     // ERROR unsupported "function literal"
	var c chan int     // ERROR unsupported "channel type"
	for i := 0; i < 2; i++ {
		defer println(i) // ERROR unsupported "defer inside a loop"
	}
	xs := []int{1, 2, 3}
	ys := xs[1:] // ERROR unsupported "sub-slicing"
	var refs []ref[int] // ERROR unsupported "cannot be stored in a slice or array"
L: // ERROR unsupported "labeled statement"
	for {
		break L
	}
	_, _, _, _, _ = m, f, c, ys, refs
}
