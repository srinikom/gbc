package main

// A read before Do returned as a borrow of the receiver (0072 decision
// 1e) keeps the group borrowed while the caller holds the result: a
// mutable use of the group (a setter, a 1d write of a once-set field)
// while it is held is rejected.

import (
	"errors"
	"fmt"
	"sync"
)

type Group struct {
	limit   int
	errOnce sync.Once
	err     error
	note    string
}

func (g *Group) report(err error) {
	g.errOnce.Do(func() {
		//gbc:take
		g.err = err
	})
}

func (g *Group) Wait() error {
	return g.err
}

func (g *Group) SetLimit(n int) { g.limit = n }

// a write of a once-set field through an exclusive borrow (1d)
func (g *Group) SetNote(s string) { g.note = s }

func (g *Group) Note() string {
	g.errOnce.Do(func() { g.note = "done" })
	return g.note
}

func main() {
	g := &Group{}
	g.report(errors.New("boom"))
	err := g.Wait()
	g.SetLimit(2) // ERROR borrow "cannot borrow *g as mutable because it is also borrowed as shared"
	fmt.Println(err)
	e2 := g.Wait()
	g.SetNote("x") // ERROR borrow "cannot borrow *g as mutable because it is also borrowed as shared"
	fmt.Println(e2, g.Note())
}
