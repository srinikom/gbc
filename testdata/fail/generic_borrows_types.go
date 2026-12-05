package main

// A borrow out of generic code cannot escape into owned storage (M59,
// docs/design/0045-generic-and-map-borrows.md decision 5); a borrowing
// struct as a type argument: translate/fail/generic_borrows_bad.go.

import "fmt"

//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s: s} }

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

func escapes() []*int {
	var out []*int
	ys := []int{1, 2}
	it := NewIter(ys)
	a, _ := it.Next()
	out = append(out, a) // ERROR type "cannot use a (type ref[int, a]) as type *int in argument to append"
	return out
}

func main() {
	fmt.Println(len(escapes()))
}
