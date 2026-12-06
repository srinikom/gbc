// gocompat

// Structs holding a WaitGroup are shared through arc[T] without a lock
// (docs/design/0060-shared-waitgroup.md decisions 5 and 6): a worker
// pool started with go p.worker(), an errgroup-like group keeping the
// first error under a mutex, a singleflight-like call waited on by
// several goroutines.
package main

import (
	"errors"
	"fmt"
	"sync"
)

// a worker pool: the WaitGroup is a field, workers are methods
type Pool struct {
	wg      sync.WaitGroup
	jobs    chan int
	results chan int
}

func NewPool(n int) *Pool {
	return &Pool{jobs: make(chan int, n), results: make(chan int, n)}
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for j := range p.jobs {
		p.results <- j * 2
	}
}

func (p *Pool) Start(n int) {
	for i := 0; i < n; i++ {
		p.wg.Add(1)
		go p.worker()
	}
}

func (p *Pool) Close() {
	close(p.jobs)
	p.wg.Wait()
	close(p.results)
}

// an errgroup-like group: the first error, under a mutex
type Group struct {
	wg  sync.WaitGroup
	mu  sync.Mutex
	msg string // the first error's message
}

// A Task is one unit of work of a Group.
type Task interface {
	Run() error
}

type step struct{ n int }

func (s step) Run() error {
	if s.n == 2 {
		return errors.New("task 2 failed")
	}
	return nil
}

func (g *Group) Go(t Task) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if err := t.Run(); err != nil {
			g.mu.Lock()
			if g.msg == "" {
				g.msg = err.Error()
			}
			g.mu.Unlock()
		}
	}()
}

func (g *Group) Wait() error {
	g.wg.Wait()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.msg == "" {
		return nil
	}
	return fmt.Errorf("%s", g.msg)
}

// a singleflight-like call: several goroutines wait for one result
type call struct {
	wg  sync.WaitGroup
	val int
}

func waitFor(c *call, out chan<- int) {
	c.wg.Wait()
	out <- c.val
}

func main() {
	p := NewPool(10)
	p.Start(3)
	for i := 1; i <= 5; i++ {
		p.jobs <- i
	}
	p.Close()
	sum := 0
	for r := range p.results {
		sum += r
	}
	fmt.Println("pool", sum)

	g := &Group{}
	for i := 0; i < 4; i++ {
		g.Go(step{i})
	}
	fmt.Println("group:", g.Wait())

	c := &call{val: 7}
	c.wg.Add(1)
	out := make(chan int, 3)
	for i := 0; i < 3; i++ {
		go waitFor(c, out)
	}
	c.wg.Done()
	total := 0
	for i := 0; i < 3; i++ {
		total += <-out
	}
	fmt.Println("waiters", total)
}
