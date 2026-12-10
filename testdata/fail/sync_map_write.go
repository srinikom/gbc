package main

// A value loaded from a sync.Map is shared with the map and every other
// loader (docs/design/0072-translator-corpus-gaps-4.md decision 5 (B)):
// it is read through a shared borrow, so a write to it needs a mutex or
// atomics inside it.

import (
	"fmt"
	"sync"
)

type plain struct{ n int }

func main() {
	var m sync.Map
	m.Store("p", &plain{})
	v, _ := m.Load("p")
	v.(*plain).n++ // ERROR mutability "cannot assign to temporary value, which is behind a shared reference"
	fmt.Println(v)
}
