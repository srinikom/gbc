// gocompat

// Thread-safe callbacks in Go input (M58,
// docs/design/0048-func-type-directives.md decision 4): a function-typed
// parameter that a wg.Go goroutine captures lowers to func(sync, ...),
// inferred (parallel, spread) or marked on an interface method (Pool.Run
// through Runner); callers pass literals capturing atomics and channels,
// and a named function. Every goroutine is joined before the helper
// returns; the leak check covers the panic recovered in a callback's
// caller.
package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
)

func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

func spread(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			work(i)
		}()
	}
	wg.Wait()
}

// Runner runs job(0) ... job(n-1), possibly at the same time.
type Runner interface {
	//gbc:param job=sync
	Run(n int, job func(i int))
}

type Pool struct{ size int }

func (p *Pool) Run(n int, job func(i int)) {
	var wg sync.WaitGroup
	for w := 0; w < p.size; w++ {
		wg.Go(func() {
			for i := w; i < n; i += p.size {
				job(i)
			}
		})
	}
	wg.Wait()
}

type Serial struct{}

func (s *Serial) Run(n int, job func(i int)) {
	for i := 0; i < n; i++ {
		job(i)
	}
}

var hits atomic.Int64

func hit(i int) { hits.Add(int64(i)) }

func squares(r Runner, n int) []int {
	out := make(chan int, n)
	r.Run(n, func(i int) { out <- i * i })
	close(out)
	var got []int
	for v := range out {
		got = append(got, v)
	}
	sort.Ints(got)
	return got
}

func safeSum(n int) (sum int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	var acc atomic.Int64
	parallel(n, func(i int) { acc.Add(int64(i)) })
	if acc.Load() > 10 {
		panic("too big")
	}
	return acc.Load(), nil
}

func main() {
	var sum atomic.Int64
	parallel(4, func(i int) { sum.Add(int64(i)) })
	spread(3, func(i int) { sum.Add(int64(10 * i)) })
	fmt.Println(sum.Load())

	parallel(5, hit)
	spread(5, hit)
	fmt.Println(hits.Load())

	fmt.Println(squares(&Pool{size: 3}, 7))
	fmt.Println(squares(&Serial{}, 4))

	fmt.Println(safeSum(4))
	fmt.Println(safeSum(6))
}
