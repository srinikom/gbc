// A deferred call whose pointer argument is reassigned afterwards is not
// moved into a deferred literal (the literal would see the new pointer;
// Go evaluated the old one at the defer), so the call keeps its argument
// borrowed until the function returns (M40 T7, 0016).
package main

import "fmt"

type counter struct{ n int }

func bump(c *counter) { c.n++ }

func main() {
	c := &counter{}
	defer bump(c)
	bump(c)             // CANNOT "cannot borrow *c as mutable more than once at a time"
	c = &counter{n: 10} // CANNOT "cannot assign to c because it is borrowed"
	fmt.Println(c.n)    // CANNOT "cannot use c.n because it is mutably borrowed"
}
