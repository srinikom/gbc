package main

// func values captured by wg.Go literals: only a local bound once to a
// function literal (whose captures are checked) or to a named function
// may be used; any other func value may hold a closure whose captures are
// not safe to share between goroutines (Rust: dyn Fn is not Send/Sync).
// func values cannot be nested in other values, so only func variables
// reach a wg.Go literal.

import "sync"

// a parameter a wg.Go literal captures is inferred thread-safe
// (func(sync) int, docs/design/0048-func-type-directives.md decision 4):
// the check moves to its callers
func param(f func() int) {
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) })
	wg.Wait()
}

func callParam(h func() int) {
	param(h) // ERROR send "cannot use h (type func() int) as a thread-safe func (func(sync) int): its captures are not known here"
}

func reassigned(g func() int) {
	k := 1
	f := func() int { return k }
	f = g
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f (type func() int): its captures are not known here"
	wg.Wait()
}

// a known closure that calls an opaque func value
func wrapped(g func() int) {
	f := func() int { return g() + 1 }
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f, which captures g (type func() int): its captures are not known here"
	wg.Wait()
}

// a known closure that calls a named function value: accepted
func viaNamed() {
	sq := square
	f := func() int { return sq(3) }
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) })
	wg.Wait()
}

func square(x int) int { return x * x }

func main() {}
