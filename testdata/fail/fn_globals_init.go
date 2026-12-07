// A package-level variable filled once by init (0055: the init becomes
// its initializer) holds function pointers only when the init stores
// named functions and capture-free literals (docs/design/0013-packages.md,
// M91 amendment): here it stores a closure made by a call, which may
// carry captured state.
package main

import "fmt"

func scaler(k int) func(int) int {
	return func(x int) int { return k * x }
}

var ops map[string]func(int) int // ERROR unsupported "package-level variable ops has a function type"

func init() {
	ops = map[string]func(int) int{
		"double": scaler(2),
	}
}

func main() {
	fmt.Println(ops["double"](2))
}
