package main

// Directive suggestions (M48 T4; M97 T2, docs/design/0073-borrowing-
// struct-shapes.md decision 3): a struct field of strings that stores
// both owned and borrowed slices suggests //gbc:clone above the field,
// which owns a copy of every borrowed store.

import "fmt"

type Buf struct{ data []string } // strings: no maybe field (0052 decision 4b)

func main() {
	src := []string{"a", "b", "c"}
	own := newBuf()
	bor := Buf{data: src[2:]} // CANNOT "add //gbc:clone above field Buf.data (line 10) to own copies of the slices stored into it"
	fmt.Println(len(own.data), len(bor.data), len(src))
}

// newBuf returns the owned Buf: not hoisted (0052 decision 4a).
func newBuf() Buf { return Buf{data: make([]string, 4)} }
