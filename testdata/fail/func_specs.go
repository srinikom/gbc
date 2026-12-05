package main

// Func specs (M58, docs/design/0048-func-type-directives.md decision 2):
// a callback lent a borrow by //gbc:param f=func(mut) cannot keep it
// past the call (stored in a captured variable or slice, captured by a
// goroutine), and a named function
// that keeps Go's modes (used as a value elsewhere) cannot take it. The
// accepted uses: testdata/run/func_specs.go; writes through a shared
// borrow: func_specs_shared.go.

import "fmt"

type Item struct {
	Name string
	Qty  int
}

//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func apply(f func(it *Item)) {
	x := &Item{"x", 1}
	f(x)
	fmt.Println(x.Qty)
}

func bump(it *Item) { it.Qty++ }

// the callback keeps the borrow in a captured variable
func keepLast(items []Item) {
	var last *Item
	forEach(items, func(it *Item) { last = it }) // ERROR type "cannot use it (type mut[Item]) as type *Item in assignment"
	fmt.Println(last.Name)
}

// the callback keeps the borrow in a captured slice
func collect(items []Item) {
	var all []*Item
	forEach(items, func(it *Item) { all = append(all, it) }) // ERROR type "cannot use it (type mut[Item]) as type *Item in argument to append"
	fmt.Println(len(all))
}

// a goroutine cannot take the borrow
func spawn(items []Item, done chan bool) {
	forEach(items, func(it *Item) {
		go func() {
			it.Qty++ // ERROR lifetime "owning closure cannot capture it (type mut[Item])"
			done <- true
		}()
	})
}

// bump is also used as a value for a parameter without the spec, so it
// keeps Go's owned *Item; no copying adapter stands in for it
func namedElsewhere(items []Item) {
	apply(bump)
	forEach(items, bump) // ERROR type "bump is also used as a function value elsewhere, so its parameters keep Go's owned modes"
}

func main() {}
