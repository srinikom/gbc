// Uses counter.Counter through the store.Store interface (M48 T12).
package main

import (
	"fmt"

	"example.com/ifacemut/counter"
	"example.com/ifacemut/store"
)

// bump adds through the interface.
func bump(s store.Store, n int) int {
	s.Add("c", n)
	return s.Total()
}

func main() {
	c := counter.New()
	store.Fill(c, []string{"a", "b", "a"})
	fmt.Println(bump(c, 10), c.Count("a"), c.Count("b"), c.Count("c"))
}
