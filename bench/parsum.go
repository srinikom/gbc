//go:build ignore

package main

// Data-parallel reduction with scoped goroutines: 4 workers borrow one
// slice through sync.WaitGroup.Go (no copying, no channels per element).

import (
	"fmt"
	"sync"
)

func sum(xs []int, workers int) int {
	var wg sync.WaitGroup
	results := make(chan int, workers)
	for w := 0; w < workers; w++ {
		wg.Go(func() {
			s := 0
			for r := 0; r < 20; r++ {
				for i := w; i < len(xs); i += workers {
					s += xs[i] ^ r
				}
			}
			results <- s
		})
	}
	wg.Wait()
	close(results)
	total := 0
	for s := range results {
		total += s
	}
	return total
}

func main() {
	xs := make([]int, 0, 5000000)
	for i := 0; i < 5000000; i++ {
		xs = append(xs, i%1000)
	}
	fmt.Println(sum(xs, 4))
}
