// exit: 2
// stderr: fatal error: goroutine stack overflow (stack size 256 KiB
// sched: user
// env: GBC_MAXPROCS=4 GBC_STACKGUARD=mprotect
package main

// sched_overflow_reuse with the stack guards forced onto the mprotect
// path (M66, docs/design/0085-goroutine-stack-reuse.md §4):
// sched_overflow_reuse runs on the probed path (guard regions on Linux
// 6.13 and later), so an overflow on a recycled cold stack is checked on
// both. 4 000 goroutines exit, more than the warm caches hold; 2 000 stay
// alive; the next one, on a cold stack, overflows.

import (
	"fmt"
	"os"
	"sync"
)

func deep(n int) int {
	var pad [64]int
	pad[n%64] = n
	return deep(n+1) + pad[n%64]
}

func main() {
	var wg sync.WaitGroup
	start := make(chan int)
	sums := make(chan int, 4000)
	for i := 0; i < 4000; i++ {
		wg.Go(func() {
			v := <-start
			sums <- v + i
		})
	}
	for i := 0; i < 4000; i++ {
		start <- 1
	}
	wg.Wait()
	close(sums)
	total := 0
	for v := range sums {
		total += v
	}

	var wg2 sync.WaitGroup
	hold := make(chan int)
	for i := 0; i < 2000; i++ {
		wg2.Go(func() {
			<-hold
		})
	}
	if len(os.Args) > 1 && os.Args[1] == "nooverflow" {
		close(hold)
		wg2.Wait()
		fmt.Println("total", total)
		return
	}
	done := make(chan int)
	go func(out chan<- int) { out <- deep(0) }(done)
	fmt.Println(<-done)
	close(hold)
	wg2.Wait()
}
