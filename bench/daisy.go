//go:build ignore

// Many live goroutines (M15): a chain of 20000 goroutines passing a value
// along, repeated 10 times (all alive at once). Go twin without clone.

package main

import "fmt"

func link(left chan<- int, right <-chan int) {
	for v := range right {
		left <- v + 1
	}
	close(left)
}

func main() {
	const n = 20000
	leftmost := make(chan int)
	left := clone(leftmost)
	for i := 0; i < n; i++ {
		right := make(chan int)
		go link(left, clone(right))
		left = right
	}
	total := 0
	for r := 0; r < 10; r++ {
		left <- r
		total += <-leftmost
	}
	close(left)
	fmt.Println(total)
}
