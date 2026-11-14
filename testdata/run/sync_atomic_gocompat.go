// gocompat

package main

// Typed atomics (docs/design/0011-sync.md) shared by scoped goroutines:
// valid Go with identical output.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Stats struct {
	requests atomic.Int64
	errors   atomic.Int32
	bytes    atomic.Uint64
	ready    atomic.Bool
}

func main() {
	var st Stats
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Go(func() {
			for i := 0; i < 2500; i++ {
				st.requests.Add(1)
				st.bytes.Add(uint64(i % 10))
				if i%100 == w {
					st.errors.Add(1)
				}
			}
		})
	}
	wg.Wait()
	fmt.Println(st.requests.Load(), st.errors.Load(), st.bytes.Load())

	fmt.Println(st.ready.Load(), st.ready.CompareAndSwap(false, true), st.ready.CompareAndSwap(false, true), st.ready.Load())
	fmt.Println(st.requests.Swap(5), st.requests.Load())
	st.requests.Store(-3)
	fmt.Println(st.requests.Add(10))

	var u atomic.Uint32
	u.Add(^uint32(0)) // subtract 1: wraps
	fmt.Println(u.Load(), u.CompareAndSwap(4294967295, 7), u.Load())

	// a counter claimed by exactly one goroutine
	var winner atomic.Int32
	var claimed atomic.Int64
	var wg2 sync.WaitGroup
	for w := 1; w <= 16; w++ {
		wg2.Go(func() {
			if winner.CompareAndSwap(0, int32(w)) {
				claimed.Add(1)
			}
		})
	}
	wg2.Wait()
	fmt.Println("claimed once:", claimed.Load() == 1, winner.Load() != 0)
}
