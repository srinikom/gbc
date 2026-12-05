package main

// Stack guards (docs/design/0017-scheduler.md, amendment "Guard regions
// (M33)"), driven by TestSchedStackGuard: 100 goroutines alive at once,
// each with its own stack and guard; with the argument "overflow" one of
// them overflows its stack instead.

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
	overflow := len(os.Args) > 1 && os.Args[1] == "overflow"
	var wg sync.WaitGroup
	start := make(chan int)
	sums := make(chan int, 100)
	for i := 0; i < 100; i++ {
		wg.Go(func() {
			v := <-start
			if overflow && i == 50 {
				v = deep(0)
			}
			sums <- v + i
		})
	}
	for i := 0; i < 100; i++ {
		start <- 1
	}
	wg.Wait()
	close(sums)
	total := 0
	for v := range sums {
		total += v
	}
	fmt.Println("total", total)
}
