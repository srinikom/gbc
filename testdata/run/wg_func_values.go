// gocompat

package main

// func values whose environment is known may be used by wg.Go literals:
// a local bound once to a function literal with thread-safe captures, and
// named functions (no environment).

import (
	"fmt"
	"sync"
)

func square(x int) int { return x * x }

func main() {
	base := 10
	add := func(x int) int { return x + base }
	sq := square
	results := make(chan int, 4)
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() { results <- add(sq(i)) })
	}
	wg.Wait()
	close(results)
	total := 0
	for v := range results {
		total += v
	}
	fmt.Println(total)
}
