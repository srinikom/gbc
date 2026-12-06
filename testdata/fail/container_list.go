package main

// container/list in Go source (docs/design/0067-linked-containers.md):
// a value read through an element borrows its list, so the list cannot
// change while the value is used (container_list_unknown.go: an element
// whose list the function cannot name).

import (
	"container/list"
	"fmt"
)

type entry struct{ key string }

func main() {
	l := list.New()
	e := l.PushBack(&entry{"a"})
	ent := e.Value.(*entry)
	l.PushBack(2) // ERROR borrow "cannot borrow *l as mutable because it is also borrowed as shared"
	fmt.Println(ent.key)
}
