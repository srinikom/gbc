package main

// Keyed literals move their elements in (docs/design/0033-go-language-
// gaps.md decision 2), as unkeyed ones do.

import "fmt"

func main() {
	s := "x"
	xs := []string{2: s}
	fmt.Println(s, xs) // ERROR move "use of moved value: s"
}
