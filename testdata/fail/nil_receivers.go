package main

// Methods on nil pointers (docs/design/0058-nilable-receivers.md): a
// receiver or parameter compared with nil may be nil in GBC too, so
// every use through it must follow a test of it that still holds.

import (
	"fmt"
	"sync"
)

type T struct {
	n    int
	next *T
}

func (t *T) Get() int { return t.n }

func (t *T) Before() int {
	n := t.n // ERROR borrow "t may be nil here"
	if t == nil {
		return 0
	}
	return n
}

func (t *T) CopyTested() int {
	if t == nil {
		fmt.Println("nil")
	}
	u := t
	if u != nil {
		return t.n // ERROR borrow "t may be nil here"
	}
	return 0
}

func (t *T) Reassigned(o *T) int {
	if o != nil {
		fmt.Println("o")
	}
	if t == nil {
		return 0
	}
	t = o
	return t.n // ERROR borrow "t may be nil here"
}

func (t *T) ClosureClears() int {
	if t == nil {
		return 0
	}
	clear := func() { t = nil }
	clear()
	return t.n // ERROR borrow "t may be nil here"
}

func (t *T) ClosureUntested() int {
	get := func() int { return t.n } // ERROR borrow "t may be nil here"
	if t == nil {
		return 0
	}
	return get()
}

func (t *T) Goroutine() int {
	var wg sync.WaitGroup
	total := 0
	var mu sync.Mutex
	wg.Add(1)
	go func() {
		defer wg.Done()
		mu.Lock()
		total += t.n // ERROR borrow "t may be nil here"
		mu.Unlock()
	}()
	wg.Wait()
	if t == nil {
		return 0
	}
	return total
}

func (t *T) Ordinary() int {
	if t != nil {
		fmt.Println("set")
	}
	return t.Get() // ERROR borrow "t may be nil here"
}

func (t *T) WrongBranch() int {
	if t == nil {
		return t.n // ERROR borrow "t may be nil here"
	}
	return 0
}

func (t *T) Print() {
	if t == nil {
		fmt.Println("<nil>")
	}
	fmt.Println(t.n) // ERROR borrow "t may be nil here"
}

// a parameter compared with nil and used before the test
func param(t *T) int {
	n := t.n // ERROR borrow "t may be nil here"
	if t == nil {
		return 0
	}
	return n
}

func main() {
	var p *T
	q := &T{n: 1}
	fmt.Println(p.Before(), q.CopyTested(), q.Reassigned(nil), q.ClosureClears(), p.ClosureUntested())
	fmt.Println(q.Goroutine(), q.Ordinary(), p.WrongBranch(), param(p))
	q.Print()
}
