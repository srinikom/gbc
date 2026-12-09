package main

// The rest of package maps in Go programs (docs/design/0071-maps-rest.md
// decisions 2 and 4): Copy of a map into itself (one writer; Go makes it
// a no-op) and a DeleteFunc callback that reads or changes the map
// DeleteFunc is walking.

import (
	"fmt"
	"maps"
)

func main() {
	m := map[string]int{"a": 1, "b": 0}
	maps.Copy(m, m) // ERROR borrow "cannot borrow m as shared because it is also borrowed as mutable"
	maps.DeleteFunc(m, func(k string, v int) bool { // ERROR borrow "cannot borrow m as mutable more than once at a time"
		delete(m, "a")
		return v == 0
	})
	maps.DeleteFunc(m, func(k string, v int) bool { // ERROR borrow "cannot borrow m as shared because it is also borrowed as mutable"
		return m["a"] == v
	})
	fmt.Println(m)
}
