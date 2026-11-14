//go:build ignore

// Contended mutex: 4 goroutines increment one shared counter 1M times
// each under mutex[T] (Go twin: sync.Mutex next to the int).

package main

import (
	"fmt"
	"sync"
)

func main() {
	counter := mutex(0)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			for i := 0; i < 1000000; i++ {
				g := counter.Lock()
				*g += 1
			}
		})
	}
	wg.Wait()
	fmt.Println(*counter.Lock())
}
