package main

import "fmt"

func show(r ref[int]) { fmt.Println(*r) }

func main() {
	x := 1
	defer show(&x)
	x = 2 // ERROR borrow "cannot assign to x because it is borrowed"
	if true {
		y := 3
		defer show(&y) // ERROR lifetime "y does not live long enough"
	}
}
