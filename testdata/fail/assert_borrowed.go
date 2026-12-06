// Comma-ok type assertions on a borrowed interface
// (docs/design/0063-translator-corpus-gaps-2.md decision 3): the
// asserted value borrows the interface's dynamic value, which a
// borrowed interface does not let the function change.
package main

import "fmt"

func zeroFirst(a any) {
	if xs, ok := a.([]int); ok {
		xs[0] = 0 // ERROR mutability "cannot assign to xs[_], which is behind a shared reference"
	}
}

func put(a any) {
	if m, ok := a.(map[string]int); ok {
		m["k"] = 1 // ERROR mutability "cannot insert into map *m, which is behind a shared reference"
	}
}

func main() {
	xs := []int{1, 2}
	zeroFirst(xs)
	put(map[string]int{})
	fmt.Println(xs)
}
