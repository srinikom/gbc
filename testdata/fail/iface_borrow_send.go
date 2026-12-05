package main

// Borrowed interfaces and goroutines (docs/design/0051-borrowed-interface-send.md):
// any value may be lent as an interface (a parameter of interface type
// that is only read borrows it, ref[I]), and the borrow is neither Send
// nor Sync, whatever value it was made from, because its dynamic type is
// not known. A parameter that a wg.Go goroutine reads is therefore lent
// as the thread-safe ref[getter, sync] (M58,
// docs/design/0048-func-type-directives.md decision 5), so the check
// moves to the callers: a value that is not safe to share is rejected
// there. The GBC-only paths are in
// testdata/gbcsyntax/fail/iface_borrow_send.go, the borrow checker's
// (closures and method values) in iface_borrow_send_walk.go.

import (
	"fmt"
	"sync"
)

type getter interface{ Get() int }

// a wg.Go literal capturing the borrowed interface
func captured(g getter) {
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(g.Get()) })
	wg.Wait()
}

// the translator's wg.Go form of Go's Add/go/Done
func addDone(g getter) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		fmt.Println(g.Get())
	}()
	wg.Wait()
}

type num struct{ n int }

func (x num) Get() int { return x.n }

//gbc:shared
type counter struct{ n int }

func (c *counter) Get() int { return c.n }

func main() {
	v := num{1}
	captured(v)
	addDone(v)
	c := &counter{2}
	captured(c) // ERROR send "as ref[getter, sync] value in argument to captured: rc handles are not thread-safe"
	addDone(c)  // ERROR send "as ref[getter, sync] value in argument to addDone: rc handles are not thread-safe"
}
