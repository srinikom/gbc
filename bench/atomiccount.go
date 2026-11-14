//go:build ignore

// Atomic counters: 4 goroutines, 5M Add each on one atomic.Int64 plus a
// private counter. Valid Go and valid GBC.

package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	var total atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			for i := 0; i < 5000000; i++ {
				total.Add(int64(i & 3))
			}
		})
	}
	wg.Wait()
	fmt.Println(total.Load())
}
