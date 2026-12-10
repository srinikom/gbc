//go:build ignore

// Goroutine exit (M66, docs/design/0085-goroutine-stack-reuse.md): 3
// rounds of 30 000 goroutines that block on one channel at once, are
// released and exit (wg.Wait). The first round measures ending many
// goroutines (more than the stack caches hold), rounds 2-3 reuse their
// stacks. 30 000 stays under the ~32 000 live-goroutine cap of the
// mprotect guard path (Linux before 6.13). Valid Go and GBC syntax.

package main

import (
	"fmt"
	"sync"
)

func main() {
	n := 30000
	total := 0
	for round := 0; round < 3; round++ {
		var wg sync.WaitGroup
		start := make(chan int)
		sums := make(chan int, n)
		for i := 0; i < n; i++ {
			wg.Go(func() {
				v := <-start
				sums <- v + i%7
			})
		}
		for i := 0; i < n; i++ {
			start <- round + 1
		}
		wg.Wait()
		close(sums)
		for v := range sums {
			total += v
		}
	}
	fmt.Println("goroutines", n, "rounds", 3, "total", total)
}
