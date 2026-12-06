//go:build gbc

package main

// sync.CountingWaitGroup (docs/design/0060-shared-waitgroup.md): it
// holds no loans and its Wait ends none, so the goroutines it counts may
// not borrow (0010's go rules apply unchanged); it is not cloneable and
// has only Add, Done and Wait. The scoped sync.WaitGroup keeps its
// rules.

import (
	"fmt"
	"sync"
)

type Box struct {
	wg sync.CountingWaitGroup
	n  int
}

func sum(xs view[int], wg arc[sync.CountingWaitGroup]) {
	defer wg.Done()
	fmt.Println(len(xs))
}

func read(r ref[int], wg arc[sync.CountingWaitGroup]) {
	defer wg.Done()
	fmt.Println(*r)
}

func borrowsCounted(r ref[int]) {
	wg := arc(sync.CountingWaitGroup{})
	xs := []int{1, 2, 3}
	wg.Add(1)
	go sum(xs[:], clone(wg)) // ERROR lifetime "go statement: argument xs[:] (type view[int]) holds a borrow"
	wg.Add(1)
	go func() { read(r, wg) }() // ERROR lifetime "owning closure cannot capture r (type ref[int])"
	x := 7
	wg.Add(1)
	go read(&x, clone(wg))   // ERROR lifetime "go statement: argument &x (type ref[int]) holds a borrow"
	go sum(xs[:], clone(wg)) // ERROR lifetime "go statement: argument xs[:] (type view[int]) holds a borrow"
	wg.Wait()                // ends no borrow: x and xs are still lent above
	go sum(xs[:], clone(wg)) // ERROR lifetime "go statement: argument xs[:] (type view[int]) holds a borrow"
	wg.Wait()
}

func methods() {
	var wg sync.CountingWaitGroup
	wg.Go(func() {})              // ERROR type "wg.Go undefined (type sync.CountingWaitGroup has methods Add, Done and Wait)"
	wg.Add()                      // ERROR type "wrong number of arguments in call to wg.Add (have 0, want 1)"
	wg.Done(1)                    // ERROR type "wrong number of arguments in call to wg.Done (have 1, want 0)"
	wg.Add("x")                   // ERROR type "cannot use \"x\""
	go wg.Wait()                  // ERROR unsupported "go statement with wg.Wait is not supported"
	_ = sync.CountingWaitGroup{1} // ERROR type "too many values in sync.CountingWaitGroup{...}"
}

func copies() {
	var wg sync.CountingWaitGroup
	w2 := clone(wg) // ERROR type "cannot clone"
	_ = w2
	b := Box{}
	c := clone(b) // ERROR type "cannot clone"
	_ = c
	fmt.Println(wg) // ERROR type "cannot format wg (type sync.CountingWaitGroup)"
}

func scoped() {
	var s sync.WaitGroup
	s.Add(1) // ERROR type "s.Add is not supported: start goroutines with s.Go(func() {...})"
	s.Done() // ERROR type "s.Done is not supported"
	s.Go(func() {})
	s.Wait()
}

func main() {
	x := 1
	borrowsCounted(&x)
	methods()
	copies()
	scoped()
}
