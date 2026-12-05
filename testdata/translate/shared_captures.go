package main

// Captured integer and bool variables shared between closures,
// goroutines and the enclosing function (M56,
// docs/design/0046-shared-captures.md decision 1): each becomes an
// arc[atomic.T], and every owning closure or goroutine literal gets a
// handle of its own.

import (
	"fmt"
	"sync"
)

func counter() (func(), func() int) {
	n := 0
	inc := func() { n++ }
	get := func() int { return n }
	return inc, get
}

func stored() {
	var hits int64
	fs := []func(){func() { hits += 2 }, func() { hits-- }}
	for i := range fs {
		fs[i]()
	}
	fs[0]()
	hits *= hits + 1
	fmt.Println("stored", hits)
}

func inLoop() {
	total := uint(0)
	var fs []func()
	for i := 0; i < 4; i++ {
		fs = append(fs, func() { total += uint(i) })
	}
	for i := range fs {
		fs[i]()
	}
	fmt.Println("loop", total)
}

func goroutine() {
	done := false
	var calls int32 = 1
	ch := make(chan bool)
	go func() {
		done = true
		calls++
		ch <- true
	}()
	<-ch
	fmt.Println("goroutine", done, calls)
}

func nested() func() func() int {
	count := 0
	return func() func() int {
		count += 10
		return func() int {
			count++
			return count
		}
	}
}

func scoped() {
	var seen uint32
	keep := []func(){}
	keep = append(keep, func() { seen |= 4 })
	var wg sync.WaitGroup
	wg.Go(func() { seen++ })
	wg.Wait()
	add := func(x uint32) { seen += x } // a borrowing closure
	add(8)
	keep[0]()
	fmt.Println("scoped", seen)
}

func main() {
	inc, get := counter()
	inc()
	inc()
	fmt.Println("counter", get())
	stored()
	inLoop()
	goroutine()
	mk := nested()
	f := mk()
	f()
	g := mk()
	fmt.Println("nested", f(), g())
	scoped()
}
