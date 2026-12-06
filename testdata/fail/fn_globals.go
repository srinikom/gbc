// A package-level variable holding function values is accepted only
// when each value it stores is a named function or a function literal
// that captures nothing (docs/design/0013-packages.md, M91 amendment): a
// closure made by a call may carry captured state, which a call through
// a shared variable could update from two goroutines at once.
package main

import "fmt"

func counter() func() int {
	n := 0
	return func() int { n++; return n }
}

func pick(double bool) func(int) int {
	if double {
		return func(x int) int { return 2 * x }
	}
	return func(x int) int { return 3 * x }
}

var next = counter() // ERROR unsupported "package-level variable next has a function type"

var ops = map[string]func(int) int{ // ERROR unsupported "package-level variable ops has a function type"
	"double": pick(true),
}

func main() {
	fmt.Println(next(), next(), ops["double"](2))
}
