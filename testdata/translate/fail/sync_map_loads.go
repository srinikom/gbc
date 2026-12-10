package main

// A variable holding a value loaded from a sync.Map is a borrow of a
// shared handle in GBC (docs/design/0072-translator-corpus-gaps-4.md
// decision 5 (B)): it is assigned only such loads, in statements of
// their own (or an if statement's init, when the else branch does not
// use it).

import (
	"fmt"
	"sync"
)

func main() {
	var m sync.Map
	m.Store("p", 1)
	w, ok := m.Load("p")
	if ok {
		w = 5 // CANNOT "w holds a value loaded from a sync.Map (a borrow of a shared handle in GBC) and is also assigned another value"
	}
	fmt.Println(w)
	if x, ok := m.Load("p"); ok { // CANNOT "write x, ok := m.Load(\"p\") as a statement of its own"
		fmt.Println(x)
	} else {
		fmt.Println(x)
	}
	for y, ok := m.Load("p"); ok; ok = false { // CANNOT "write y, ok := m.Load(\"p\") as a statement of its own"
		fmt.Println(y)
	}
}
