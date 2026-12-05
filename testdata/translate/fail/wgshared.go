// A goroutine started through wg.Go (0043 decision 7) writing a slice
// element another goroutine writes is rejected by the borrow checker.
package main

import (
	"fmt"
	"sync"
)

// a goroutine writing a slice element another goroutine writes
func shared(n int) []int {
	var wg sync.WaitGroup
	out := make([]int, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) { // CANNOT "cannot borrow out as mutable more than once at a time"
			out[i] = i
			wg.Done()
		}(i)
	}
	wg.Wait()
	return out
}

func main() {
	fmt.Println(shared(2))
}
