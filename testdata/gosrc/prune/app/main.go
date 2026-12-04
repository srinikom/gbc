// A program whose dependency has unreachable reflect code (M50 T8,
// TestPruneUnreachable): it builds and prints what go run prints.
package main

import (
	"fmt"

	"example.com/plib"
)

func main() {
	b := lib.Box{N: 2}
	fmt.Println(lib.Sum([]int{1, 2, b.N}), lib.Count(3))
}
