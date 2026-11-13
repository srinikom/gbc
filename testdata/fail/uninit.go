package main

import "fmt"

type H struct{ N int }

func (h mut[H]) Drop() {}

func main() {
	var r ref[int]
	fmt.Println(*r) // ERROR init "use of possibly uninitialized r"
	var h H
	fmt.Println(h.N) // ERROR init "use of possibly uninitialized h"
	var q ref[int]
	x := 1
	if x > 0 {
		q = &x
	}
	fmt.Println(*q) // ERROR init "use of possibly uninitialized q"
}
