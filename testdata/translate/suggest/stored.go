package main

// Directive suggestions (M48 T4): a struct field that stores both owned
// and borrowed slices suggests //gbc:clone above the statement storing
// the borrowed one.

import "fmt"

type Buf struct{ data []byte }

func main() {
	src := []byte("hello world")
	own := newBuf()
	bor := Buf{data: src[2:]} // CANNOT "add //gbc:clone above line 14 to copy the stored slices"
	fmt.Println(len(own.data), len(bor.data), len(src))
}

// newBuf returns the owned Buf: not hoisted (0052 decision 4a).
func newBuf() Buf { return Buf{data: make([]byte, 4)} }
