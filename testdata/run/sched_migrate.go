// gocompat
package main

// Goroutines migrating between workers while they park (M25,
// docs/design/0017-scheduler.md "Run queues"): a ring of goroutines
// passes tokens, so each handoff readies the next one into the running
// worker's runnext while idle workers steal from the local queues; ring
// members yield, sleep, take a mutex and start scoped helpers between
// handoffs, and CPU-bound goroutines keep the other workers busy. The
// output does not depend on the schedule. Run 100 times on 1, 2 and 8
// workers when the scheduler changes (progress/M25-scheduler-scaling.md).

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

var moved atomic.Int64
type counter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

var total counter

func member(id int, laps int, in <-chan int, out chan<- int, done chan<- bool) {
	for k := 0; k < laps; k++ {
		v := <-in
		switch (v + id) % 7 {
		case 0:
			runtime.Gosched()
		case 1:
			time.Sleep(time.Duration((v+id)%5) * time.Microsecond)
		case 2:
			total.mu.Lock()
			total.n += id
			total.mu.Unlock()
		case 3:
			var wg sync.WaitGroup
			for h := 0; h < 3; h++ {
				wg.Go(func() { moved.Add(1) })
			}
			wg.Wait()
		}
		out <- v + 1
	}
	done <- true
}

func spin(n int) int {
	s := 0
	for i := 0; i < n; i++ {
		s += i % 7
		if i%1000 == 0 {
			runtime.Gosched()
		}
	}
	return s
}

func busy(n int, out chan<- int) { out <- spin(n) }

func main() {
	const ring = 24
	const laps = 400
	done := make(chan bool, ring)
	first := make(chan int, 1)
	in := first
	for id := 0; id < ring-1; id++ {
		next := make(chan int)
		go member(id, laps, in, next, done)
		in = next
	}
	go member(ring-1, laps, in, first, done)

	sums := make(chan int, 4)
	for c := 0; c < 4; c++ {
		go busy(200000, sums)
	}

	first <- 0 // one token: every member handles it laps times
	for m := 0; m < ring; m++ {
		<-done
	}
	cpu := 0
	for c := 0; c < 4; c++ {
		cpu += <-sums
	}
	total.mu.Lock()
	fmt.Println("token", <-first, "cpu", cpu, "helpers", moved.Load() > 0, "mutex", total.n > 0)
	total.mu.Unlock()
}
