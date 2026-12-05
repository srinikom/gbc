// A generic //gbc:borrows struct follows 0008's storage rules (M59,
// docs/design/0045-generic-and-map-borrows.md; 0026 decision 2): it
// cannot be stored in a slice, a map, a box or a channel (a local box
// x := &S{...} holds a value since M68, 0052 decision 3). Converted
// from gbcsyntax/fail/generics_borrow_types.go.
package main

import "fmt"

//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func main() {
	zs := []string{"z"}
	its := []Iter[string]{{s: zs[:]}} // CANNOT "Iter borrows and cannot be stored in a slice or array"
	m := map[int]Iter[string]{}       // CANNOT "Iter borrows and cannot be stored in a map"
	n := pos(&Iter[string]{s: zs[:]}) // CANNOT "Iter borrows and cannot be stored in a box"
	ch := make(chan Iter[string])     // CANNOT "Iter borrows and cannot be sent over a channel"
	fmt.Println(len(its), len(m), n, ch == nil)
}

func pos(it *Iter[string]) int { return it.i }
