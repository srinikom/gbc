package main

// sync.Once (docs/design/0072-translator-corpus-gaps-4.md decision 1c):
// a field the Once's Do sets and no literal sets is read where no Do
// dominates through Peek (its zero value until Do finishes); a channel
// field is set to nil.

import (
	"errors"
	"fmt"
	"sync"
)

type Group struct {
	wg      sync.WaitGroup
	sem     chan int
	errOnce sync.Once
	err     error
	who     int
}

func (g *Group) Go(id int, fail bool) {
	g.wg.Add(1)
	go func() {
		defer func() { g.wg.Done() }()
		if fail {
			g.errOnce.Do(func() {
				g.err = errors.New("failed")
				g.who = id
			})
		}
	}()
}

func (g *Group) Wait() string {
	g.wg.Wait()
	if g.err != nil {
		return fmt.Sprint(g.err, " by ", g.who)
	}
	return "ok"
}

type limiter struct{ sem chan int }

func (l *limiter) SetLimit(n int) {
	if n < 0 {
		l.sem = nil
		return
	}
	l.sem = make(chan int, n)
}

func main() {
	g := &Group{}
	fmt.Println(g.err == nil, g.who)
	g.Go(1, false)
	g.Go(2, true)
	fmt.Println(g.Wait())
	var l limiter
	l.SetLimit(2)
	fmt.Println(cap(l.sem))
	l.SetLimit(-1)
	fmt.Println(l.sem == nil)
}
