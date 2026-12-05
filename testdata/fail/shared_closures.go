package main

// Shared-callable closures (docs/design/0032-shared-closures.md decisions
// 1-2): the unsafe neighbours stay rejected.

import (
	"fmt"
	"sync"
)

// an exclusively capturing closure is not shared-callable: the first
// goroutine takes it
func excl() {
	total := 0
	add := func(x int) { total += x }
	var wg sync.WaitGroup
	//gbc:move
	wg.Go(func() { add(1) })
	wg.Go(func() { add(2) }) // ERROR move "use of moved value: add"
	wg.Wait()
}

//gbc:shared
type Count struct{ n int }

// shared-callable, but it captures a value that is not Sync
func notSync() {
	counts := map[string]*Count{}
	read := func(k string) int { return len(counts) + len(k) }
	var wg sync.WaitGroup
	wg.Go(func() { read("a") }) // ERROR send "the goroutine cannot call read, which captures counts (type map[string]rc[cell[Count]])"
	wg.Go(func() { read("b") }) // ERROR send "the goroutine cannot call read, which captures counts (type map[string]rc[cell[Count]])"
	wg.Wait()
}

// a func parameter the goroutines capture is inferred thread-safe
// (func(sync), docs/design/0048-func-type-directives.md decision 4): a
// caller's literal writing its capture is rejected there
func param(f func()) {
	var wg sync.WaitGroup
	wg.Go(func() { f() })
	wg.Go(func() { f() })
	wg.Wait()
}

func callParam() {
	n := 0
	param(func() { n++ }) // ERROR send "it changes n, which the goroutines calling it would share"
	fmt.Println(n)
}

// goroutines borrowing f keep its captures borrowed until Wait
func writeWhileShared() {
	k := 1
	f := func() int { return k }
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(f()) })
	k = 2 // ERROR borrow "cannot assign to k because it is borrowed"
	wg.Wait()
}

// a live closure keeps its shared captures borrowed
func borrowWhileCalled() {
	k := 1
	f := func() int { return k }
	r := &k // ERROR borrow "cannot borrow k as mutable because it is also borrowed as shared"
	fmt.Println(f())
	*r = 3
}

// reassigned: f is not shared-callable, so g captures it exclusively and
// is not shared-callable either
func reassigned() {
	k := 1
	f := func() int { return k }
	g := func() int { return f() }
	var wg sync.WaitGroup
	//gbc:move
	wg.Go(func() { fmt.Println(g()) }) // ERROR send "the goroutine cannot call g, which captures f (type func() int)"
	wg.Go(func() { fmt.Println(g()) }) // ERROR move "use of moved value: g" // ERROR send "the goroutine cannot call g, which captures f"
	wg.Wait()
	f = func() int { return 0 }
	fmt.Println(f())
}

func main() {}
