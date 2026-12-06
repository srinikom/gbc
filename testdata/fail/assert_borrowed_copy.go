// A Copy result of a comma-ok assertion on a borrowed interface
// (docs/design/0063-translator-corpus-gaps-2.md decision 3) that the
// function changes is not made a copy: it stays the reference GBC types
// it, and GBC rejects the change.
package main

import "fmt"

func bump(a any) int {
	n, ok := a.(int)
	if ok {
		n++ // ERROR type "n++ (non-numeric type ref[int])"
	}
	return n
}

func main() {
	fmt.Println(bump(1))
}
