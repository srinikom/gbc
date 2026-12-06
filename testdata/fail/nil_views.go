// nil where a view is expected is the empty view
// (docs/design/0066-translator-corpus-gaps-3.md decision 3), but a view
// still cannot be compared with nil (docs/limitations.md).
package main

import "fmt"

func empty(xs []int) bool {
	return xs == nil // ERROR type "invalid operation: mismatched types view[int] and untyped nil"
}

func main() {
	fmt.Println(empty(nil))
}
