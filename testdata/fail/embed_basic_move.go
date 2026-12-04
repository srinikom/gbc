package main

// Embedded basic types (M22, docs/design/0024-go-compat-gaps.md decision
// 5): an embedded string is moved and borrowed like any field.

import "fmt"

type T struct {
	int
	string
}

func main() {
	t := T{1, "a"}
	//gbc:move
	s := t.string
	fmt.Println(s, t.string) // ERROR move "use of moved value: t.string"

	u := T{2, "b"}
	p := &u.string
	u.string = "c" // ERROR borrow "cannot assign to u.string because it is borrowed"
	fmt.Println(*p)
}
