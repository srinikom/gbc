// Errors in two packages of a dependency and in the main package (M50
// T4, TestDepDiagnostics): reported at module path and line, grouped
// per package, each with the fix that applies.
package main

import (
	"fmt"

	"example.com/lib/dup"
	"example.com/lib/pair"
)

func main() {
	a, b := pair.Two()
	x, y := dup.Both([]int{1})
	s := []int{1}
	t := s
	t[0] = 2
	fmt.Println(a.N, b.N, x, y, s, t)
}
