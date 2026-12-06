//go:build gbc

package main

// Defined owning closure types (docs/design/0063-translator-corpus-gaps-2.md
// decision 7): two defined types with the same underlying type are not
// assignable to each other (Go's rule).

import "fmt"

type Op *func(a, b int) int

type Op2 *func(a, b int) int

func main() {
	var o Op = &func(a, b int) int { return a * b }
	var p Op2 = o // ERROR type "cannot use o (type Op) as type Op2"
	fmt.Println(p == nil)
}
