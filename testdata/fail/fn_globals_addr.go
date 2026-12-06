// Taking the address of a function-pointer package-level variable to
// write through it is a write after initialization too
// (docs/design/0013-packages.md, M91 amendment): the global stays a
// read-only function pointer.
package main

import "fmt"

func double(x int) int { return 2 * x }
func triple(x int) int { return 3 * x }

var scale = double

func swap() {
	p := &scale // ERROR translate "package-level variable scale is modified after initialization"
	*p = triple
}

func main() {
	swap()
	fmt.Println(scale(2))
}
