//go:build ignore

package main

import (
	"fmt"
	"sync"
)

func main() {
	var mu sync.Mutex
	counter := 0
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			for i := 0; i < 1000000; i++ {
				mu.Lock()
				counter += 1
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	fmt.Println(counter)
}
