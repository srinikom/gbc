// A re-entrant lock of a //gbc:shared sync value (M48 T9): Apply holds
// the Counter's lock while f reads it through another handle. Go prints
// 1; GBC panics with "mutex already locked by this goroutine" at line 20
// (TestSharedSyncRelock) instead of deadlocking.
package main

import "fmt"

//gbc:shared sync
type Counter struct{ n int }

func (c *Counter) Apply(f func(int) int) {
	c.n = f(c.n)
}

func main() {
	c := &Counter{}
	other := c
	c.Apply(func(x int) int {
		return x + other.n + 1
	})
	fmt.Println(c.n)
}
