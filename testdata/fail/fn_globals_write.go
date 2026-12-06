// A function-pointer package-level variable is never written after its
// initializer (docs/design/0013-packages.md, M91 amendment): a write
// could race with a call in another goroutine.
package main

import "fmt"

func double(x int) int { return 2 * x }
func triple(x int) int { return 3 * x }

var scale = double

func useTriple() {
	scale = triple // ERROR translate "package-level variable scale is modified after initialization"
}

func main() {
	useTriple()
	fmt.Println(scale(2))
}
