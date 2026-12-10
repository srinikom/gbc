// exit: 2
// stderr: fatal error: goroutine stack overflow (stack size 256 KiB
// sched: user
// env: GBC_MAXPROCS=4
package main

// Stack overflow on a recycled cold stack (M66,
// docs/design/0085-goroutine-stack-reuse.md §4): 4 000 goroutines alive
// at once exit, more than the warm stack caches hold (4 workers x 64 plus
// 1 024), so the rest go to the cold list (memory released, guard kept).
// Then 2 000 goroutines stay alive, exhausting the warm caches, and the
// next one, started on a cold stack, overflows: the fatal error and exit
// status are those of a new stack. TestSchedStackReuse runs it with the
// argument "nooverflow" and GBC_STATS=1 to see cold stacks served.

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
