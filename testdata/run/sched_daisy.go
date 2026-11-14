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

func main() {
	const n = 10000
	leftmost := make(chan int)
	left := clone(leftmost)
	for i := 0; i < n; i++ {
		right := make(chan int)
		go link(left, clone(right))
		left = right
	}
	fmt.Println("goroutines:", runtime.NumGoroutine())
	left <- 0
	fmt.Println("chain:", <-leftmost)

	total := 0
	for round := 0; round < 1000; round++ {
		var wg sync.WaitGroup
		parts := make([]int, 4)
		rest := mut(parts[:])
		for k := 0; k < 4; k++ {
			part, tail := split(rest, 1)
			rest = tail
			wg.Go(func() { part[0] = round + k })
		}
		wg.Wait()
		for _, p := range parts {
			total += p
		}
	}
	fmt.Println("rounds:", total)
}
