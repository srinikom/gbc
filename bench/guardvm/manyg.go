//go:build ignore

// More than 32 000 live goroutines (M33 T2): n goroutines (argument,
// default 100000) block on one channel at once, then main releases them.
// Before Linux 6.13 (mprotect guards, two mappings per stack) more than
// ~32 000 exceed the default vm.max_map_count; bench/guardvm/run.sh runs
// it in a guest with guard regions. Valid Go and Go input to gbc.

package main

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

func main() {
	n := 100000
	if len(os.Args) > 1 {
		v, err := strconv.Atoi(os.Args[1])
		if err == nil {
			n = v
		}
	}
	var wg sync.WaitGroup
	start := make(chan int)
	sums := make(chan int, 1024)
	for i := 0; i < n; i++ {
		wg.Go(func() {
			v := <-start
			sums <- v + i%7
		})
	}
	done := make(chan int)
	go func() {
		total := 0
		for v := range sums {
			total += v
		}
		done <- total
	}()
	for i := 0; i < n; i++ {
		start <- 1
	}
	wg.Wait()
	close(sums)
	fmt.Println("goroutines", n, "total", <-done)
}
