// Re-slicing up to the capacity (docs/design/0066-translator-corpus-gaps-3.md
// decision 1) is an in-place resize only for element types that own
// nothing: math/big's reuse shape on a slice of pointers or strings is
// still a borrow of the receiver (reslice_cap_borrow.go: a resize while
// a view of the slice is live).
package main

import "fmt"

type T struct{ n int }

type ptrs []*T

func (z ptrs) make(n int) ptrs {
	if n <= cap(z) {
		return z[:n] // ERROR type "cannot use z[:n] (type view[*T]) as type ptrs in return statement; a sub-slice borrows its slice in GBC (add //gbc:result borrows(z)"
	}
	return make(ptrs, n)
}

type names []string

func (z names) make(n int) names {
	if n <= cap(z) {
		return z[:n] // ERROR type "cannot use z[:n] (type view[string]) as type names in return statement"
	}
	return make(names, n)
}

func main() {
	var p ptrs
	p = p.make(2)
	var s names
	s = s.make(2)
	fmt.Println(len(p), len(s))
}
