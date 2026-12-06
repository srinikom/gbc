//go:build gbc

package main

// Nil-able references (docs/design/0058-nilable-receivers.md decision
// 3): every use through one must be dominated by a nil test of that
// very reference, still valid where it is used.

import (
	"fmt"
	"sync"
)

type C struct {
	n    int
	next *C
}

func plain(c ref[C]) int { return c.n }

func (c ref[C]) Get() int { return c.n }

func (c ref[C, nil]) Before() int {
	n := c.n // ERROR borrow "c may be nil here"
	if c == nil {
		return 0
	}
	return n
}

func (c ref[C, nil]) CopyTested() int {
	d := c
	if d != nil {
		return c.n // ERROR borrow "c may be nil here"
	}
	return 0
}

func (c ref[C, nil]) Reassigned(o ref[C, nil]) int {
	if c == nil {
		return 0
	}
	c = o
	return c.n // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) ReassignedInLoop(o ref[C, nil]) int {
	if c == nil {
		return 0
	}
	t := 0
	for i := 0; i < 2; i++ {
		t += c.n // ERROR borrow "c may be nil here"
		c = o
	}
	return t
}

func (c ref[C, nil]) WrongBranch() int {
	if c == nil {
		return c.n // ERROR borrow "c may be nil here"
	}
	return 0
}

func (c ref[C, nil]) WrongShortCircuit() bool {
	return c == nil && c.n > 0 // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) OtherTested(o ref[C, nil]) int {
	if o == nil {
		return 0
	}
	return c.n // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) ClosureAssigns() int {
	if c == nil {
		return 0
	}
	reset := func() { c = nil }
	reset()
	return c.n // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) CondOverwritten() int {
	ok := c != nil
	p := mut(ok)
	*p = true
	if ok {
		return c.n // ERROR borrow "c may be nil here"
	}
	return 0
}

func (c ref[C, nil]) ClosureUntested() int {
	get := func() int { return c.n } // ERROR borrow "c may be nil here"
	return get()
}

func (c ref[C, nil]) ClosureTestedLater() int {
	get := func() int { return c.n } // ERROR borrow "c may be nil here"
	if c == nil {
		return 0
	}
	return get()
}

func (c ref[C, nil]) Goroutine() int {
	var wg sync.WaitGroup
	wg.Go(func() {
		fmt.Println(c.n) // ERROR borrow "c may be nil here"
	})
	wg.Wait()
	return 0
}

func (c ref[C, nil]) Printed() {
	fmt.Println(c) // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) Passed() int {
	return plain(c) // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) Method() int {
	return c.Get() // ERROR borrow "c may be nil here"
}

func (c ref[C, nil]) Deferred() {
	defer func() {
		fmt.Println(c.n) // ERROR borrow "c may be nil here"
	}()
}

func (c ref[C, nil]) NextUntested() int {
	if c == nil {
		return 0
	}
	return c.next.n // a *C field is a box: Go's nil check at run time, not this rule
}

func (c mut[C, nil]) Write() {
	c.n = 1 // ERROR borrow "c may be nil here"
}

func main() {}
