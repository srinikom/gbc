//go:build gbc

package main

import (
	"fmt"
	"maps"
)

// The rest of package maps (docs/design/0071-maps-rest.md): Copy,
// DeleteFunc and Insert borrow their map mutably for the whole call, so
// the source, the callback or an earlier borrow cannot reach it.

func main() {
	m := map[string]int{"a": 1}
	maps.Copy(mut(m), &m) // ERROR borrow "cannot borrow m as shared because it is also borrowed as mutable"
	maps.DeleteFunc(mut(m), func(k string, v int) bool { // ERROR borrow "cannot borrow m as mutable more than once at a time"
		delete(m, "x")
		return false
	})
	maps.DeleteFunc(mut(m), func(k string, v int) bool { // ERROR borrow "cannot borrow m as shared because it is also borrowed as mutable"
		return m["a"] == v
	})
	p := &m["a"]
	maps.DeleteFunc(mut(m), func(k string, v int) bool { return v == 1 }) // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
	fmt.Println(*p)
	s := map[string][]int{"x": {1}}
	q := &s["x"]
	maps.DeleteFunc(mut(s), func(k string, v ref[[]int]) bool { return len(*v) > 0 }) // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	fmt.Println(len(*q))
	maps.Insert(mut(s), maps.All(&s)) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
}
