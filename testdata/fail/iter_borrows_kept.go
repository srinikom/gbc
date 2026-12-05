package main

// Iterators yielding borrows (M58 T7,
// docs/design/0048-func-type-directives.md decision 6): a yielded borrow
// lives for one loop iteration, so it cannot be kept in a variable or a
// slice declared outside the loop, and the iterator itself borrows its
// source, so it cannot be returned where a plain iter.Seq[*Item] (one
// that owns what it yields) is expected. Writes and moves of the source:
// iter_borrows.go.

import (
	"fmt"
	"iter"
)

type Item struct {
	Name string
	Qty  int
}

//gbc:result borrows(s)
func Values(s []Item) iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		for i := range s {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

func keepLast(xs []Item) {
	var last *Item
	for p := range Values(xs) {
		last = p // ERROR type "cannot use p (type ref[Item]) as type *Item in assignment"
	}
	fmt.Println(last.Name)
}

func collect(xs []Item) {
	var all []*Item
	for p := range Values(xs) {
		all = append(all, p) // ERROR type "cannot use p (type ref[Item]) as type *Item in argument to append"
	}
	fmt.Println(len(all))
}

func dangling() iter.Seq[*Item] {
	xs := []Item{{"a", 1}}
	return Values(xs) // ERROR type "cannot use Values(...) (type func(func(ref[Item]) bool)) as type func(func(*Item) bool) in return statement"
}

func main() {}
