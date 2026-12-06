package main

// container/list elements whose list cannot be named
// (docs/design/0067-linked-containers.md decisions 3 and 8).

import (
	"container/list"
	"fmt"
)

// show has no list: e's values live in a list it cannot name.
func show(e *list.Element) {
	fmt.Println(e.Value) // CANNOT "cannot tell which list e belongs to"
}

func pick(a, b *list.List, first bool) {
	e := a.Front()
	if !first {
		e = b.Back()
	}
	fmt.Println(e.Value) // CANNOT "e may be an element of more than one list (a, b)"
}

func main() {
	l := list.New()
	e := l.PushBack(1)
	show(e)
	pick(l, list.New(), true)
	m := l.Init() // CANNOT "the result of (*list.List).Init is not provided by GBC"
	fmt.Println(m.Len())
}
