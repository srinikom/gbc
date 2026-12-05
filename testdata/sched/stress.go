package main

// Scheduler stress (docs/design/0017-scheduler.md), driven by
// internal/driver/sched_test.go: two producers feed chains of stages over
// channels of random capacities; stages yield, sleep, take a mutex and
// spawn helper goroutines at random; a merger selects between the chains;
// scoped workers hammer a mutex meanwhile. The output depends only on the
// seed (os.Args[1]), never on the schedule.

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var hits atomic.Int64
type counter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

var locked counter

type rng struct{ s uint64 }

func (r *rng) next(n int) int {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return int(r.s % uint64(n))
}

func helper(v int, done chan<- int) { done <- v * 2 }

func stage(seed uint64, in <-chan int, out chan<- int) {
	r := rng{seed*2654435761 + 1}
	for v := range in {
		switch r.next(10) {
		case 0:
			runtime.Gosched()
		case 1:
			time.Sleep(time.Duration(r.next(30)) * time.Microsecond)
		case 2:
			locked.mu.Lock()
			locked.n += 1
			locked.mu.Unlock()
		case 3:
			done := make(chan int)
			go helper(v, done)
			if <-done != 2*v {
				panic("helper")
			}
		}
		hits.Add(1)
		out <- v
	}
	close(out)
}

func produce(from, to int, out chan<- int) {
	for v := from; v <= to; v++ {
		out <- v
	}
	close(out)
}

// chain starts n stages after src and returns the last channel.
func chain(r *rng, n int, src chan int) chan int {
	cur := src
	for i := 0; i < n; i++ {
		next := make(chan int, r.next(4))
		go stage(uint64(r.next(1000000)), cur, next)
		cur = next
	}
	return cur
}

func merge(a <-chan int, b <-chan int, out chan<- int) {
	aDone, bDone := false, false
	for !aDone || !bDone {
		if aDone {
			v, ok := <-b
			if !ok {
				bDone = true
				continue
			}
			out <- v
		} else if bDone {
			v, ok := <-a
			if !ok {
				aDone = true
				continue
			}
			out <- v
		} else {
			select {
			case v, ok := <-a:
				if !ok {
					aDone = true
				} else {
					out <- v
				}
			case v, ok := <-b:
				if !ok {
					bDone = true
				} else {
					out <- v
				}
			}
		}
	}
	close(out)
}

func main() {
	seed, _ := strconv.Atoi(os.Args[1])
	r := rng{uint64(seed)*0x9E3779B97F4A7C15 + 7}
	const n = 3000
	s1 := make(chan int, r.next(3))
	s2 := make(chan int, r.next(3))
	go produce(1, n/2, s1)
	go produce(n/2+1, n, s2)
	k1, k2 := 1+r.next(4), 1+r.next(4)
	a := chain(&r, k1, s1)
	b := chain(&r, k2, s2)
	out := make(chan int, r.next(3))
	go merge(a, b, out)

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			for i := 0; i < 500; i++ {
				locked.mu.Lock()
				locked.n += 1
				locked.mu.Unlock()
			}
		})
	}
	sum := 0
	for v := range out {
		sum += v
	}
	wg.Wait()
	locked.mu.Lock()
	defer locked.mu.Unlock()
	fmt.Println("seed", seed, "stages", k1, k2, "sum ok", sum == n*(n+1)/2, "hits", hits.Load(), "locks >= 2000", locked.n >= 2000)
}
