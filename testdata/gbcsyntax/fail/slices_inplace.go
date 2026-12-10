//go:build gbc

package main

// slices.Delete and slices.Insert (docs/design/0072-translator-corpus-
// gaps-4.md decision 12 (B)) write the slice in place: no view or
// element borrow of it may be live across the statement, the slice must
// be writable, and the values inserted are moved (borrow, mutability and
// move errors; slices_inplace_types.go has the type errors).

import (
	"fmt"
	"slices"
)

type Tag struct{ name string }

type Holder struct{ items []Tag }

func views() {
	s := []Tag{{"a"}, {"b"}, {"c"}}
	v := s[1:]
	s = slices.Delete(s, 0, 1) // ERROR borrow "cannot assign to s because it is borrowed"
	fmt.Println(len(v))
	p := &s[0]
	s = slices.Insert(s, 0, Tag{"x"}) // ERROR borrow "cannot assign to s because it is borrowed"
	fmt.Println(p.name)
}

func moved() {
	s := []Tag{{"a"}}
	t := Tag{"y"}
	s = slices.Insert(s, 0, t)
	fmt.Println(t.name, len(s)) // ERROR move "use of moved value: t"
}

func shared(h ref[Holder]) {
	h.items = slices.Delete(h.items, 0, 1) // ERROR mutability "cannot assign to h.items, which is behind a shared reference"
}

func main() {
	views()
	moved()
	h := Holder{items: []Tag{{"h"}}}
	shared(&h)
}
