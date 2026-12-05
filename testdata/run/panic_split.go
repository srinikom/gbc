// gocompat
// exit: 2
// stderr: slice bounds out of range [4:4] with length 3
package main

// Adjacent halves defined in one statement, one of them written, are a
// split (docs/design/0040-go-source-mode.md, "Split inference"); a split
// point past the end panics with the split's bounds.

import "fmt"

func main() {
	xs := []int{1, 2, 3}
	lo, hi := xs[:2], xs[2:]
	lo[0] = 1
	fmt.Println(lo, hi)
	n := len(xs) + 1
	a, b := xs[:n], xs[n:]
	a[0] = 1
	fmt.Println(a, b)
}
