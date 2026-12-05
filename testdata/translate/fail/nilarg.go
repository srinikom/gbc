// nil passed for a pointer parameter compared with nil (0043 decision
// 4): the parameter is not folded, and a borrow of a nil-able box cannot
// take a nil or a local's address.
package main

import "fmt"

type cfg struct{ n int }

func label(c *cfg) int {
	if c == nil {
		return 0
	}
	return c.n
}

func main() {
	x := cfg{1}
	fmt.Println(label(&x), label(nil)) // CANNOT "cannot use nil (untyped nil) as ref[*cfg] value"
}
