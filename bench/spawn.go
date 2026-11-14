//go:build ignore

// Goroutine creation (M15): 1000 rounds of 1000 short scoped goroutines
// (wg.Go) that each fill one element (split gives each goroutine its own
// mutview); then the sum. Go twin indexes the shared slice.

package main

import (
	"fmt"
	"sync"
)

func main() {
	total := 0
	xs := make([]int, 1000)
	for round := 0; round < 1000; round++ {
		var wg sync.WaitGroup
		rest := mut(xs[:])
		for i := 0; i < 1000; i++ {
			part, tail := split(rest, 1)
			rest = tail
			wg.Go(func() { part[0] = round + i })
		}
		wg.Wait()
		for _, x := range xs {
			total += x
		}
	}
	fmt.Println(total)
}
