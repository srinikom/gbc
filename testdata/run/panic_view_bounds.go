// gocompat
// exit: 2
// stderr: panic: runtime error: slice bounds out of range [2:5] with length 4
package main

import "fmt"

//gbc:result borrows(v)
func window(v []int, lo int, hi int) []int { return v[lo:hi] }

func main() {
	xs := []int{1, 2, 3, 4}
	fmt.Println(window(xs[:], 1, 3))
	fmt.Println(window(xs[:], 4, 4)) // empty view at the end is fine
	fmt.Println("before")
	fmt.Println(window(xs[:], 2, 5))
	fmt.Println("unreachable")
}
