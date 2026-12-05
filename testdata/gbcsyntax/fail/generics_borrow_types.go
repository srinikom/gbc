//go:build gbc

package main

// Borrowing generic structs follow 0008's storage rules
// (docs/design/0026-borrowing-generics.md decision 2): they cannot be
// stored in slices, maps, boxes or channels, and a borrowing field cannot
// refer to another borrowing struct. Go input reaches the storage cases
// since M59, but the translator rejects them before the checker
// (translate/fail/generic_borrows_storage.go), so the checker's own
// messages are tested here.

import "fmt"

type Iter[T any, a lifetime] struct {
	s view[T, a]
	i int
}

type Keep[T any, a lifetime] struct {
	r ref[Iter[T, a], a] // ERROR unsupported "reference field cannot point to Iter[T, a], which itself holds references"
}

func main() {
	zs := []string{"z"}
	its := []Iter[string]{Iter[string]{s: zs[:]}} // ERROR unsupported "cannot be stored in a slice"
	m := map[int]Iter[string]{} // ERROR unsupported "cannot be stored in a map"
	b := &Iter[string]{s: zs[:]} // ERROR unsupported "cannot be stored in a box"
	ch := make(chan Iter[string]) // ERROR unsupported "cannot be stored in"
	fmt.Println(len(its), len(m), b.i, ch == nil)
}
