// gocompat
package main

// A read before Do returned as a borrow of the receiver
// (docs/design/0072-translator-corpus-gaps-4.md decision 1e): errgroup's
// Wait returns g.err after g.wg.Wait(), where no Do dominates the read.
// GBC returns a ref[error] borrowing the group (&g.errOnce.Peek().err):
// the static zero value before any Do, the group after. Wait is called
// before any goroutine reported (nil), after goroutines without errors
// (nil) and after several failed (the first error). Callers keep the
// result in a variable, compare it and the call with nil, print it and
// pass it to errors.Is and errors.As. The errors own a counted
// resource, dropped with the group (the leak check).

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ id int }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type taskError struct {
	id  int
	res *Res
}

func (e *taskError) Error() string { return fmt.Sprintf("task %d failed (res %d)", e.id, e.res.id) }

type token struct{}

type Group struct {
	wg      sync.WaitGroup
	sem     chan token
	errOnce sync.Once
	err     error
}

// Wait returns the first error, or nil: a borrow of g in GBC
func (g *Group) Wait() error {
	g.wg.Wait()
	return g.err
}

func (g *Group) Go(f func() error) {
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
			})
		}
	}()
}

func (g *Group) SetLimit(n int) {
	if n < 0 {
		g.sem = nil
		return
	}
	g.sem = make(chan token, n)
}

var errSentinel = errors.New("sentinel")

func run(name string, fails []int, sentinel int) {
	g := &Group{}
	if err := g.Wait(); err == nil {
		fmt.Println(name, "before: nil")
	}
	for i := 0; i < 4; i++ {
		failing := false
		for _, f := range fails {
			if f == i {
				failing = true
			}
		}
		g.Go(func() error {
			if i == sentinel {
				return fmt.Errorf("task %d: %w", i, errSentinel)
			}
			if failing {
				return &taskError{id: i, res: &Res{id: i * 10}}
			}
			return nil
		})
	}
	err := g.Wait()
	if err != nil {
		// several goroutines may fail: which error is first varies, so
		// only its kind is printed
		var te *taskError
		ok := errors.As(err, &te)
		fmt.Println(name, "failed:", ok, errors.Is(err, errSentinel))
	} else {
		fmt.Println(name, "wait:", err, err == nil)
	}
	fmt.Println(name, "again nil:", g.Wait() == nil, g.Wait() != nil)
}

func single() {
	g := &Group{}
	g.Go(func() error { return &taskError{id: 7, res: &Res{id: 70}} })
	err := g.Wait()
	fmt.Println("single:", err)
	err = g.Wait()
	fmt.Println("single again:", err)
}

func main() {
	run("none", nil, -1)
	run("one", []int{2}, -1)
	run("several", []int{0, 1, 3}, -1)
	run("sentinel", nil, 2)
	single()
}
