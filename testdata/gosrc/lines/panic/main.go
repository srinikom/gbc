// A Go program that panics in pick (line 9), called from main (line
// 15): with #line directives a debugger and addr2line name these Go
// lines (M47 T8).
package main

import "fmt"

func pick(xs []int, i int) int {
	return xs[i]
}

func main() {
	xs := []int{1, 2, 3}
	fmt.Println(pick(xs, 1))
	fmt.Println(pick(xs, len(xs)+2))
}
