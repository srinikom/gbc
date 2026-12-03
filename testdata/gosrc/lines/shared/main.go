// A conflicting borrow of a //gbc:shared value (M48 T8): Apply holds an
// exclusive borrow of the Counter while f reads it through another
// handle. Go prints 1; GBC panics with "cell already mutably borrowed"
// at line 20 (TestSharedBorrowPanic), a class 2 difference.
package main

import "fmt"

//gbc:shared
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
