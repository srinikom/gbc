//go:build gbc

package main

// Defined owning closure types (docs/design/0063-translator-corpus-gaps-2.md
// decision 7): calling one needs exclusive access, as for *func.

import "fmt"

type Op *func(a, b int) int

func call(f ref[Op]) int {
	return (*f)(1, 2) // ERROR mutability "cannot call *f through a shared reference"
}

func main() {
	var o Op = &func(a, b int) int { return a * b }
	fmt.Println(call(&o))
}
