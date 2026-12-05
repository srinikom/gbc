// gocompat
// tsan: skip (ThreadSanitizer cannot track 10000 threads or fibers)
package main

// Many goroutines (docs/design/0017-scheduler.md): a chain of 10000
// goroutines, all alive at once, each adding one to the value it receives
// from its right neighbour and passing it to its left one; then 1000
// rounds of start-and-finish goroutines that reuse cached stacks.

import (
	"fmt"
	"runtime"
	"sync"
)

func link(left chan<- int, right <-chan int) {
	v := <-right
	left <- v + 1
}

// spread starts one scoped goroutine per element of parts (split into
// disjoint one-element mutviews).
func spread(parts []int, round int) {
	var wg sync.WaitGroup
	rest := parts
	for k := 0; k < 4; k++ {
		part, tail := rest[:1], rest[1:]
		rest = tail
		wg.Go(func() { part[0] = round + k })
	}
	wg.Wait()
}

func main() {
	const n = 10000
	leftmost := make(chan int)
	left := leftmost
	for i := 0; i < n; i++ {
		right := make(chan int)
		go link(left, right)
		left = right
	}
	fmt.Println("goroutines:", runtime.NumGoroutine())
	left <- 0
	fmt.Println("chain:", <-leftmost)

	total := 0
	for round := 0; round < 1000; round++ {
		parts := make([]int, 4)
		spread(parts, round)
		for _, p := range parts {
			total += p
		}
	}
	fmt.Println("rounds:", total)
}
