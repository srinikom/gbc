//go:build gbc

package main

// sort and slices built-ins: argument kinds and element constraints
// (docs/design/0014-stdlib.md).

import (
	"slices"
	"sort"
)

type P struct{ x int }

func main() {
	xs := []int{3, 1, 2}
	sort.Ints(&xs) // ERROR mutability "in argument to sort.Ints: the elements may be changed, pass mut(xs)"
	sort.Ints(xs)  // ERROR mutability "pass mut(xs)"
	ps := []P{{1}}
	slices.Sort(mut(ps))                                        // ERROR type "P does not satisfy cmp.Ordered (type argument for T of Sort)"
	_ = slices.Contains(&ps, P{1})                              // ERROR type "slices.Contains needs a comparable element type"
	sort.Slice(mut(ps), func(a, b P) bool { return a.x < b.x }) // ERROR type "as type func(ref[P], ref[P]) bool in argument to sort.Slice"
	sort.Strings(mut(xs))                                       // ERROR type "as type mutview[string] in argument to sort.Strings"
	var arr [3]int
	slices.Sort(mut(arr))   // ERROR type "pass mut(arr[:]) for an array"
	slices.Shuffle(mut(xs)) // ERROR unsupported "slices.Shuffle is not provided by GBC's package slices"
	ss := []string{"a"}
	_ = slices.Contains(&ss, "a") // ERROR type "pass &\"a\""
	_ = sort.Search(3)            // ERROR type "not enough arguments in call to sort.Search"
}
