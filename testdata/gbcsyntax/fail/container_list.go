//go:build gbc

package main

// container/list's value accessors borrow the list
// (docs/design/0067-linked-containers.md decisions 4 and 8): a value
// borrowed from the list cannot be used across a change of the list,
// cannot outlive it, and a list cannot be appended to itself.

import (
	"container/list"
	"fmt"
)

type entry struct{ key string }

func keep(l ref[list.List]) ref[any] {
	var m list.List
	e := m.PushBack(1)
	return m.Value(e) // ERROR lifetime "cannot return a reference to local variable m"
}

func main() {
	l := list.New()
	e := l.PushBack(&entry{"a"})

	ent := l.Value(e).(*entry)
	l.PushBack(2) // ERROR borrow "cannot borrow *l as mutable because it is also borrowed as shared"
	fmt.Println(ent.key)

	w := l.ValueMut(e).(*entry)
	fmt.Println(l.Len()) // ERROR borrow "cannot borrow *l as shared because it is also borrowed as mutable"
	w.key = "b"

	v := l.Value(e)
	l.Remove(e) // ERROR borrow "cannot borrow *l as mutable because it is also borrowed as shared"
	fmt.Println(v)

	l.PushBackList(&*l) // ERROR borrow "cannot borrow *l as mutable because it is also borrowed as shared"
	fmt.Println(keep(&*l))
}
