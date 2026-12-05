package main

// %p formats an address (M41 T11, docs/design/0037-utility-packages.md
// decision 5): a pointer, slice, map or channel. Go prints
// %!p(int=5) for any other operand; GBC rejects it in a constant format
// (run/fmt_pointer.go has the accepted forms).

import "fmt"

type point struct{ x, y int }

func main() {
	n := 5
	fmt.Printf("%p\n", n)           // ERROR type "fmt.Printf format %p has arg n of wrong type int"
	s := fmt.Sprintf("%p", "text")  // ERROR type "has arg \"text\" of wrong type string"
	fmt.Printf("%p\n", point{1, 2}) // ERROR type "%p needs a pointer, slice, map or channel"
	fmt.Printf("%#p %p\n", &n, 2.5) // ERROR type "has arg 2.5 of wrong type float64"
	fmt.Println(s)
}
