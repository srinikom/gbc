// env: GBC_MAXPROCS=1
package main

// runtime.Gosched (docs/design/0017-scheduler.md): with a single worker
// thread a spinning goroutine must yield for others to run; NumGoroutine
// and GOMAXPROCS report the scheduler's state.

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
)

var stop atomic.Bool

func main() {
	fmt.Println("procs >= 1:", runtime.GOMAXPROCS(0) >= 1)
	fmt.Println("goroutines:", runtime.NumGoroutine())
	var wg sync.WaitGroup
	var yields atomic.Int64
	wg.Go(func() {
		for !stop.Load() {
			yields.Add(1)
			runtime.Gosched()
		}
	})
	ch := make(chan int)
	wg.Go(func() {
		s := 0
		for v := range ch {
			s += v
		}
		fmt.Println("sum:", s)
	})
	fmt.Println("goroutines:", runtime.NumGoroutine())
	for i := 1; i <= 100; i++ {
		ch <- i
	}
	close(ch)
	for yields.Load() == 0 {
		runtime.Gosched() // main yields too, until the spinner has run
	}
	stop.Store(true)
	wg.Wait()
	fmt.Println("yielded:", yields.Load() > 0)
	fmt.Println("goroutines:", runtime.NumGoroutine())
}
