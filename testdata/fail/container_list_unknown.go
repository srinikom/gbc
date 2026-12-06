package main

// container/list in Go source (docs/design/0067-linked-containers.md
// decision 3): an element whose list the function cannot name.

import (
	"container/list"
	"fmt"
)

func show(e *list.Element) {
	fmt.Println(e.Value) // ERROR translate "cannot tell which list e belongs to"
}

func main() {
	l := list.New()
	show(l.PushBack(1))
}
