// Stale directives (M48 T3, docs/design/0040-go-source-mode.md decision
// 3): the //gbc:clone below is needed because a is printed after b is
// written. TestStaleDirectives removes that use of a: the copy is then a
// plain move, the directive changes nothing, and the translator warns
// (an error with -strict).
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	//gbc:clone
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
