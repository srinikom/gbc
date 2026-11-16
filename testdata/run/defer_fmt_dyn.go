// gocompat
package main

import "fmt"

func show(format string, n int) {
	defer fmt.Printf(format, n)
	fmt.Println("before", n)
}

func loop(format string) {
	for i := 0; i < 3; i++ {
		defer fmt.Printf(format, i)
	}
}

func main() {
	loop("loop %d\n")
	f := "deferred %d\n"
	defer fmt.Printf(f, 3)
	g := "two: %s %d\n"
	r := &g
	defer fmt.Printf(*r, "x", 2)
	show("from show %d\n", 7)
	fmt.Println("main body")
}
