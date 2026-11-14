//go:build ignore

// Goroutine creation (M15): 1000 rounds of 1000 short scoped goroutines
// (wg.Go) that each fill one element; then the sum.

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
		for i := 0; i < len(xs); i++ {
			wg.Go(func() { xs[i] = round + i })
		}
		wg.Wait()
		for _, x := range xs {
			total += x
		}
	}
	fmt.Println(total)
}
