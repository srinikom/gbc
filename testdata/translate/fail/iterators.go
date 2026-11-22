// A pointer lent by a library iterator (slices.All lends ref[*T] in GBC,
// docs/design/0014-stdlib.md "Library iterators") cannot be kept: Go
// shares the pointee, and a clone would be a second object.
package main

import (
	"fmt"
	"slices"
)

type node struct{ v int }

func main() {
	ns := []*node{{1}, {2}}
	var keep []*node
	for _, n := range slices.All(ns) {
		keep = append(keep, n) // CANNOT "cannot use n (type ref[*node]) as type *node in argument to append"
	}
	fmt.Println(len(keep))
}
