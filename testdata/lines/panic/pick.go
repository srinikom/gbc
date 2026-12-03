// pick panics on line 9 when i is out of range: with #line directives a
// debugger and addr2line name this GBC line (M51 T9,
// docs/design/0041-c-package-tree.md decision 8).
package main

// pick returns element i of n zeros plus i; i >= n panics.
func pick(n, i int) int {
	xs := make([]int, n)
	t := xs[i] + i
	return t
}
