//go:build gbc

package main

// sync.CountingWaitGroup (docs/design/0060-shared-waitgroup.md): a
// counter shared through arc or a package-level variable, whose
// goroutines own what they use (go statements cannot borrow). Add, Done
// and Wait work through any shared access; several goroutines may wait
// at once; the WaitGroup is reused after Wait; the leak check verifies
// that the last handle frees the pool.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Pool struct {
	wg   sync.CountingWaitGroup
	jobs chan int
	out  chan int
}

func (p ref[Pool]) work() {
	defer p.wg.Done()
	for j := range p.jobs {
		p.out <- j * j
	}
}

// a package-level WaitGroup: 'static, Sync
var started sync.CountingWaitGroup

type Call struct {
	wg  sync.CountingWaitGroup
	val int
}

func waiter(c arc[Call], seen chan<- int) {
	c.wg.Wait() // several goroutines wait for the same call
	seen <- c.val
}

func count(n int, total arc[atomic.Int64], wg arc[sync.CountingWaitGroup]) {
	defer wg.Done()
	total.Add(int64(n))
}

func main() {
	p := arc(Pool{jobs: make(chan int, 8), out: make(chan int, 8)})
	for i := 0; i < 3; i++ {
		p.wg.Add(1)
		q := clone(p)
		go func() { q.work() }()
	}
	for i := 1; i <= 4; i++ {
		p.jobs <- i
	}
	close(p.jobs)
	p.wg.Wait()
	close(p.out)
	sum := 0
	for v := range p.out {
		sum += v
	}
	fmt.Println("pool:", sum)

	// a global counting WaitGroup
	started.Add(2)
	for i := 0; i < 2; i++ {
		go func() { started.Done() }()
	}
	started.Wait()
	fmt.Println("started")

	// one call, three waiters: the call is ready once Done runs
	c := arc(Call{val: 42})
	c.wg.Add(1)
	seen := make(chan int, 3)
	for i := 0; i < 3; i++ {
		go waiter(clone(c), clone(seen))
	}
	c.wg.Done()
	got := 0
	for i := 0; i < 3; i++ {
		got += <-seen
	}
	fmt.Println("waiters:", got)

	// reuse after Wait, through an arc handle passed to each goroutine
	wg := arc(sync.CountingWaitGroup{})
	total := arc(_new_total())
	for round := 1; round <= 3; round++ {
		for i := 1; i <= 10; i++ {
			wg.Add(1)
			go count(i*round, clone(total), clone(wg))
		}
		wg.Wait()
		fmt.Println("round", round, total.Load())
	}

	// Wait on a zero counter returns at once; Add(0) is a no-op
	var z sync.CountingWaitGroup
	z.Add(0)
	z.Wait()
	fmt.Println("done")
}

func _new_total() atomic.Int64 {
	var n atomic.Int64
	return n
}

// The equivalent Go program (its go run output is the golden):
//
//	type Pool struct {
//		wg   sync.WaitGroup
//		jobs chan int
//		out  chan int
//	}
//
//	func (p *Pool) work() {
//		defer p.wg.Done()
//		for j := range p.jobs {
//			p.out <- j * j
//		}
//	}
//
//	var started sync.WaitGroup
//
//	type Call struct {
//		wg  sync.WaitGroup
//		val int
//	}
//
//	func waiter(c *Call, seen chan<- int) {
//		c.wg.Wait()
//		seen <- c.val
//	}
//
//	func count(n int, total *atomic.Int64, wg *sync.WaitGroup) {
//		defer wg.Done()
//		total.Add(int64(n))
//	}
//
//	func main() {
//		p := &Pool{jobs: make(chan int, 8), out: make(chan int, 8)}
//		for i := 0; i < 3; i++ {
//			p.wg.Add(1)
//			go p.work()
//		}
//		for i := 1; i <= 4; i++ {
//			p.jobs <- i
//		}
//		close(p.jobs)
//		p.wg.Wait()
//		close(p.out)
//		sum := 0
//		for v := range p.out {
//			sum += v
//		}
//		fmt.Println("pool:", sum)
//		started.Add(2)
//		for i := 0; i < 2; i++ {
//			go func() { started.Done() }()
//		}
//		started.Wait()
//		fmt.Println("started")
//		c := &Call{val: 42}
//		c.wg.Add(1)
//		seen := make(chan int, 3)
//		for i := 0; i < 3; i++ {
//			go waiter(c, seen)
//		}
//		c.wg.Done()
//		got := 0
//		for i := 0; i < 3; i++ {
//			got += <-seen
//		}
//		fmt.Println("waiters:", got)
//		var wg sync.WaitGroup
//		var total atomic.Int64
//		for round := 1; round <= 3; round++ {
//			for i := 1; i <= 10; i++ {
//				wg.Add(1)
//				go count(i*round, &total, &wg)
//			}
//			wg.Wait()
//			fmt.Println("round", round, total.Load())
//		}
//		var z sync.WaitGroup
//		z.Add(0)
//		z.Wait()
//		fmt.Println("done")
//	}
