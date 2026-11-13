// exit: 2
// stderr: makeslice: cap out of range
package main

import "fmt"

func main() {
	n := 1 << 62
	fmt.Println("before")
	xs := make([]int, n)
	fmt.Println(len(xs))
}
