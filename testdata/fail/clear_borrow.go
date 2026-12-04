package main

// clear borrows its map or slice exclusively (docs/design/0033-go-
// language-gaps.md decision 5): not while it is ranged over or borrowed,
// and new(v) moves v.

import "fmt"

func ranged() {
	m := map[string]int{"a": 1}
	for k := range m {
		clear(m) // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
		fmt.Println(k)
	}
}

func borrowed() {
	s := []string{"a"}
	first := &s[0]
	clear(s) // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	fmt.Println(*first)
}

func moved() {
	s := "x"
	//gbc:move
	p := new(s)
	fmt.Println(s, *p) // ERROR move "use of moved value: s"
}

func main() {
	ranged()
	borrowed()
	moved()
}
