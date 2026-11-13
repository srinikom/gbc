// exit: 2
// stderr: slice bounds out of range [4:4] with length 3
package main

import "fmt"

func main() {
	xs := []int{1, 2, 3}
	lo, hi := split(xs[:], 2)
	fmt.Println(lo, hi)
	n := len(xs) + 1
	lo, hi = split(xs[:], n)
	fmt.Println(lo, hi)
}
