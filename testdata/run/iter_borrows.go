// gocompat

// Iterators yielding borrows (M58 T7,
// docs/design/0048-func-type-directives.md decision 6): //gbc:result
// borrows(s) on an iter.Seq[*T] / iter.Seq2[K, *V] result lowers the
// yielded pointers to ref[T] (mut[T] when s is pinned mutview), so a
// range loop reads (or, through Edit, updates) the elements in place
// without copying them. The loops break early, nest two iterators over
// one slice, and a panic in a loop body is recovered by the caller.
package main

import (
	"fmt"
	"iter"
	"strings"
)

type Item struct {
	Name string
	Tags []string
	Qty  int
}

// All yields the index and a pointer to each element of s.
//
//gbc:result borrows(s)
func All[T any](s []T) iter.Seq2[int, *T] {
	return func(yield func(int, *T) bool) {
		for i := range s {
			if !yield(i, &s[i]) {
				return
			}
		}
	}
}

// Backward yields the elements of s from the last to the first.
//
//gbc:result borrows(s)
func Backward(s []Item) iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		for i := len(s) - 1; i >= 0; i-- {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

// Edit yields each element of s for update.
//
//gbc:param s=mutview
//gbc:result borrows(s)
func Edit(s []Item) iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		for i := range s {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

func total(items []Item) int {
	n := 0
	for _, it := range All(items) {
		n += it.Qty
	}
	return n
}

func firstTagged(items []Item, tag string) string {
	for it := range Backward(items) {
		for _, t := range it.Tags {
			if t == tag {
				return it.Name
			}
		}
	}
	return "none"
}

func pairs(items []Item) int {
	n := 0
	for i, a := range All(items) {
		for j, b := range All(items) {
			if i < j && a.Qty == b.Qty {
				n++
			}
		}
	}
	return n
}

func checked(items []Item) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	for _, it := range All(items) {
		if it.Qty < 0 {
			panic("negative " + it.Name)
		}
	}
	return nil
}

func main() {
	items := []Item{{"bolt", []string{"m6"}, 3}, {"nut", nil, 5}, {"washer", []string{"m6", "zinc"}, 3}}
	fmt.Println(total(items))
	for it := range Edit(items) {
		it.Qty *= 10
		it.Name = strings.ToUpper(it.Name)
	}
	fmt.Println(items[0].Name, items[0].Qty, total(items))
	fmt.Println(firstTagged(items, "m6"), firstTagged(items, "brass"))
	fmt.Println(pairs(items))
	for i, s := range All([]string{"x", "y"}) {
		fmt.Println(i, *s)
	}
	fmt.Println(checked(items))
	items[1].Qty = -1
	fmt.Println(checked(items))
}
