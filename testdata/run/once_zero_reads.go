// gocompat
package main

// Reads before Do (docs/design/0072-translator-corpus-gaps-4.md
// decision 1c): a field a Once's Do sets, which no composite literal
// sets, reads as its zero value until Do finishes, and may be read
// where no Do dominates the read: errgroup's Wait returns g.err after
// g.wg.Wait(), not after a Do. The goroutines report their errors
// through errOnce.Do; the first error wins, a group without errors
// returns nil. The semaphore field is a channel that SetLimit sets to
// nil or a new channel. The destructor counter stays 0 while values
// live; the leak check covers their destruction on every path.

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type token struct{}

type Group struct {
	wg      sync.WaitGroup
	sem     chan token
	errOnce sync.Once
	err     error
	who     int
	res     *Res
	seen    atomic.Int64
}

// Wait reads the error after wg.Wait(): every Do has finished
func (g *Group) Wait() error {
	g.wg.Wait()
	if g.err != nil {
		fmt.Println("failed by", g.who, "holding", g.res.name)
	}
	if g.err == nil {
		return nil
	}
	return errors.New(g.err.Error())
}

// Failed may run while a Do runs: it sees nil or the whole error
func (g *Group) Failed() bool { return g.err != nil && g.who >= 0 }

func (g *Group) Go(id int, f func() error) {
	if g.sem != nil {
		g.sem <- token{}
	}
	g.wg.Add(1)
	go func() {
		defer func() {
			if g.sem != nil {
				<-g.sem
			}
			g.wg.Done()
		}()
		if err := f(); err != nil {
			g.errOnce.Do(func() {
				//gbc:take
				g.err = err
				g.who = id
				g.res = &Res{name: fmt.Sprint("res", id)}
			})
		}
	}()
}

// Watch starts a goroutine that may run while a Do runs: it sees nil
// or the whole error
func (g *Group) Watch() {
	g.wg.Add(1)
	go func() {
		defer func() { g.wg.Done() }()
		if g.Failed() {
			g.seen.Add(1)
		}
	}()
}

// SetLimit-style nil channel field
type limiter struct{ sem chan token }

func (l *limiter) SetLimit(n int) {
	if n < 0 {
		l.sem = nil
		return
	}
	l.sem = make(chan token, n)
}

func newGroup(limit int) *Group {
	var l limiter
	l.SetLimit(limit)
	return &Group{sem: l.sem}
}

func run(limit, failA, failB int, first bool) {
	g := newGroup(limit)
	fmt.Println("before:", g.Failed(), g.err == nil, g.who)
	for i := 0; i < 5; i++ {
		g.Go(i, func() error {
			if i == failA || i == failB {
				return fmt.Errorf("task %d failed", i)
			}
			return nil
		})
	}
	err := g.Wait()
	fmt.Println("wait:", err, g.Failed())
	if first {
		// the first group: earlier groups are freed when their last
		// goroutine ends, which may be after a later run starts
		fmt.Println("drops:", drops.Load())
	}
}

// a Do function that panics after a partial write: the Once is done,
// later reads see what it wrote
type Slot struct {
	once  sync.Once
	count int
	note  string
}

func (s *Slot) fill(fail bool) {
	defer func() { fmt.Println("recovered:", recover()) }()
	s.once.Do(func() {
		s.count = 7
		if fail {
			panic("fill failed")
		}
		s.note = "complete"
	})
}

func (s *Slot) Show() string { return fmt.Sprint(s.count, " [", s.note, "]") }

func main() {
	run(1, 2, 4, true)
	run(-1, -1, -1, false)
	run(2, 3, -1, false)

	// readers racing with the Do
	g := newGroup(-1)
	for i := 0; i < 8; i++ {
		if i%2 == 0 {
			g.Go(1, func() error { return errors.New("racer") })
		} else {
			g.Watch()
		}
	}
	fmt.Println(g.Wait() != nil, g.seen.Load() <= 4)

	s := &Slot{}
	fmt.Println(s.Show())
	s.fill(true)
	s.fill(false)
	fmt.Println(s.Show())
}
