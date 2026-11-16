package main

// Uses of a nil-able element-pointer result that the index rewrite cannot
// express (M23, docs/design/0025-translator-lifetimes.md decision 4). The
// accepted forms are in testdata/translate/search.go.

import "fmt"

type Item struct {
	name string
	qty  int
}

func find(items []Item, name string) *Item {
	for i := range items {
		if items[i].name == name {
			return &items[i]
		}
	}
	return nil
}

func show(it *Item) { fmt.Println(it.name) }

type Holder struct{ it *Item }

func main() {
	items := []Item{{"a", 1}, {"b", 2}}

	r := find(items, "a")
	saved := r // CANNOT "r (the result of find) is stored"
	fmt.Println(saved.qty)

	q := find(items, "b")
	show(q) // CANNOT "q (the result of find) is passed on"

	x := find(items, "a")
	y := find(items, "b")
	if x == y { // CANNOT "x (the result of find) is compared with another pointer"
		fmt.Println("same")
	}
	if y != nil {
		fmt.Println(y.qty)
	}

	z := find(items, "a")
	items = append(items, Item{"c", 3}) // CANNOT "items is reassigned while z (the result of find, an index into it in GBC) is in use"
	if z != nil {
		z.qty++
	}

	h := Holder{it: find(items, "b")} // CANNOT "the result of find (nil or a pointer into items) becomes an index"
	fmt.Println(h.it != nil)

	w := find(items[1:], "b") // CANNOT "find(…) returns an index into its argument items, which must be a variable or field"
	fmt.Println(w != nil)

	c := find(items, "a")
	get := func() int { return c.qty } // CANNOT "c (the result of find, an index in GBC) cannot be captured by a closure"
	fmt.Println(get())

	f := find // CANNOT "find returns nil or a pointer into items and is translated to return an index; it cannot be used as a function value"
	fmt.Println(f(items, "a") != nil)
}
