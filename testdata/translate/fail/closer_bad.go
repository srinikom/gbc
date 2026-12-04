// //gbc:closer misuse (M48 T15): a value receiver (the closed flag
// could not be recorded), a Close with arguments, a type with its own
// Drop method, and a positional literal of a closer type.
package main

import "fmt"

type A struct{ n int }

//gbc:closer // CANNOT "//gbc:closer: Close needs a pointer receiver"
func (a A) Close() {}

type B struct{ n int }

//gbc:closer // CANNOT "//gbc:closer: Close must take no arguments and return nothing or an error"
func (b *B) Close(force bool) int { return 0 }

type C struct{ n int }

//gbc:drop
func (c *C) Drop() {}

//gbc:closer // CANNOT "//gbc:closer: C has a method or field named Drop"
func (c *C) Close() {}

type D struct{ n int }

//gbc:closer
func (d *D) Close() { fmt.Println("close", d.n) }

func main() {
	d := &D{1} // CANNOT "use field names in this D literal (//gbc:closer adds a hidden field)"
	fmt.Println(A{}, (&B{}).Close(false), C{}, d.n)
}
