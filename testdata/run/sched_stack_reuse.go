// gocompat
// env: GBC_MAXPROCS=4
package main

// Recycled goroutine stacks show no stale data (M66,
// docs/design/0085-goroutine-stack-reuse.md §4): 2 000 goroutines alive
// at once fill a large local array and exit, more than the warm stack
// caches hold (4 workers x 64 plus 1 024), so later goroutines run on
// recycled warm and cold stacks (memory released, guard kept). Each later
// goroutine reads its own zero-valued locals before writing them.

import (
	"fmt"
	"sync"
)

const n = 2000

func fill(k int) int {
	var a [2048]int
	for i := range a {
		a[i] = k + i + 1
	}
	s := 0
	for _, v := range a {
		s += v
	}
	return s
}

func fresh(k int) int {
	var a [2048]int
	var b [64]int
	nonzero := 0
	for _, v := range a {
		if v != 0 {
			nonzero++
		}
	}
	for _, v := range b {
		if v != 0 {
			nonzero++
		}
	}
	a[k%2048] = k
	return nonzero*1000000 + a[k%2048]
}

func phase(work func(int) int) (int, int) {
	var wg sync.WaitGroup
	start := make(chan int)
	out := make(chan int, n)
	for i := 0; i < n; i++ {
		wg.Go(func() {
			<-start
			out <- work(i)
		})
	}
	for i := 0; i < n; i++ {
		start <- 1
	}
	wg.Wait()
	close(out)
	total, big := 0, 0
	for v := range out {
		total += v
		if v >= 1000000 {
			big++
		}
	}
	return total, big
}

func main() {
	t, _ := phase(fill)
	fmt.Println("filled", t)
	for round := 1; round <= 3; round++ {
		t2, stale := phase(fresh)
		fmt.Println("round", round, "sum", t2, "stale", stale)
	}
}
