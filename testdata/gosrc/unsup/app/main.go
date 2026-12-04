// A program reaching a dependency's reflect code through same (M50 T9,
// TestUnsupportedReached).
package main

import (
	"fmt"

	"example.com/ulib"
)

func same(a, b []int) bool { return lib.Equal(a, b) }

func main() {
	xs := []int{1, 2}
	fmt.Println(lib.Sum(xs), same(xs, []int{1, 2}), same(xs, []int{2, 1}))
}
