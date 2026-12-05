package main

// Borrowed results in func specs (M58 T4,
// docs/design/0048-func-type-directives.md decisions 1-2): a callback
// whose result is lent (func(ref)ref) cannot return its own local or a
// shared borrow as mutable, and the function calling it cannot change
// the element while the result lives, nor hold two mutable results of
// one slice at once. Accepted uses: testdata/run/func_spec_results.go.

import "fmt"

type Item struct {
	Name string
	Qty  int
}

//gbc:param key=func(ref)ref
func total(items []Item, key func(it *Item) *int) int {
	s := 0
	for i := range items {
		s += *key(&items[i])
	}
	return s
}

//gbc:param key=func(ref)ref
func firstThenClear(items []Item, key func(it *Item) *int) int {
	p := key(&items[0])
	items[0].Qty = 0 // ERROR borrow "cannot assign to items[_].Qty because it is borrowed"
	return *p
}

//gbc:param pick=func(mut)mut
func swapFirst(items []Item, pick func(it *Item) *int) {
	a := pick(&items[0])
	b := pick(&items[1]) // ERROR borrow "cannot borrow pick as mutable more than once at a time" // ERROR borrow "cannot borrow items[_] as mutable more than once at a time"
	*a, *b = *b, *a
}

//gbc:param pick=func(ref)mut
func readOnly(items []Item, pick func(it *Item) *int) {
	for i := range items {
		*pick(&items[i]) = 0
	}
}

func local(items []Item) int {
	return total(items, func(it *Item) *int {
		x := it.Qty * 2
		return &x // ERROR lifetime "cannot return a reference to local variable x"
	})
}

func sharedAsMut(items []Item) {
	readOnly(items, func(it *Item) *int { return &it.Qty }) // ERROR mutability "cannot borrow it.Qty as mutable, as it is behind a shared reference; pick lends its arguments to the callback shared"
}

func main() {
	items := []Item{{"bolt", 3}, {"nut", 5}}
	fmt.Println(firstThenClear(items, func(it *Item) *int { return &it.Qty }))
	swapFirst(items, func(it *Item) *int { return &it.Qty })
	fmt.Println(local(items))
	sharedAsMut(items)
}
