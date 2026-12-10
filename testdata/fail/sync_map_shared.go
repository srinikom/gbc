package main

// sync.Map values are shared between goroutines (docs/design/0072-
// translator-corpus-gaps-4.md decision 5 (B)): a value that is not
// thread-safe (an rc handle of a //gbc:shared type) cannot be stored.

import (
	"fmt"
	"sync"
)

//gbc:shared
type node struct {
	name string
	next *node
}

func main() {
	var m sync.Map
	a := &node{name: "a"}
	b := &node{name: "b", next: a}
	m.Store("n", a) // ERROR send "cannot use a (type rc[cell[node]]) as any value in argument to sync.Map.Store: an interface value may be sent to or shared between goroutines, and rc handles are not thread-safe"
	fmt.Println(b.next.name)
}
