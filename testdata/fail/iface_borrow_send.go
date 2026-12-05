package main

// Borrowed interfaces and goroutines (docs/design/0051-borrowed-interface-send.md):
// any value may be lent as an interface (a parameter of interface type
// that is only read borrows it, ref[I]), and the borrow is neither Send
// nor Sync, whatever value it was made from, because its dynamic type is
// not known. Each path by which it could reach another goroutine is
// rejected here; the GBC-only paths are in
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
	wg.Go(func() { fmt.Println(g.Get()) }) // ERROR send "wg.Go: the goroutine cannot use g (type ref[getter]): it holds a borrowed interface (ref[getter]), which may refer to a value that is not safe to share between goroutines"
	wg.Wait()
}

// the translator's wg.Go form of Go's Add/go/Done
func addDone(g getter) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // ERROR send "wg.Go: the goroutine cannot use g (type ref[getter]): it holds a borrowed interface"
		defer wg.Done()
		fmt.Println(g.Get())
	}()
	wg.Wait()
}

type num struct{ n int }

func (x num) Get() int { return x.n }

func main() {
	v := num{1}
	captured(v)
	addDone(v)
}
