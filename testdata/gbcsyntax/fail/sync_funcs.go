//go:build gbc

package main

// Thread-safe function values (docs/design/0048-func-type-directives.md
// decision 3): every way to obtain a func(sync, ...) whose calls could
// race, or whose environment is unknown, is rejected. Accepted uses:
// testdata/gbcsyntax/run/sync_funcs.go.

import (
	"fmt"
	"sync"
)

type counter struct{ c cell[int] }

func (x ref[counter]) Get() int { return *x.c.Borrow() }

type num struct{ n int }

func (x ref[num]) Get() int { return x.n }

type getter interface{ Get() int }

func parallel(n int, work func(sync, i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

// a literal that writes what it captures: two goroutines would race
func writesCapture() {
	total := 0
	parallel(2, func(i int) { total += i }) // ERROR send "cannot use this function literal as a thread-safe func (func(sync, int)): it changes total, which the goroutines calling it would share"
	fmt.Println(total)
}

// a literal capturing a value that is not Sync
func capturesCell() {
	c := counter{cell(1)}
	parallel(2, func(i int) { _ = c.Get() }) // ERROR send "it captures c (type counter): it contains a cell[int], which checks its borrows without synchronization"
}

// a literal capturing an rc handle
func capturesRc() {
	r := rc(5)
	parallel(2, func(i int) { _ = *r + i }) // ERROR send "it captures r (type rc[int]): rc handles are not thread-safe"
}

// a literal capturing a borrowed interface (0051)
func capturesIfaceRef(g ref[getter]) {
	parallel(2, func(i int) { _ = g.Get() }) // ERROR send "it captures g (type ref[getter]): it holds a borrowed interface"
}

// a literal calling a plain func parameter: its calls may update its
// captures, and its environment is unknown
func callsPlainParam(cb func(i int)) {
	parallel(2, func(i int) { cb(i) }) // ERROR send "it calls cb, which is not thread-safe"
}

// a plain func parameter, converted directly
func plainParam(cb func(i int)) {
	parallel(2, cb) // ERROR send "cannot use cb (type func(int)) as a thread-safe func (func(sync, int)): its captures are not known here"
}

// a variable assigned twice may hold any closure
func reassigned() {
	f := func(i int) {}
	n := 0
	f = func(i int) { n++ }
	parallel(2, f) // ERROR send "cannot use f (type func(int)) as a thread-safe func (func(sync, int)): its captures are not known here"
}

// a local bound once to a literal that writes its capture
func localWrites() {
	n := 0
	f := func(i int) { n += i }
	parallel(2, f) // ERROR send "cannot use f (type func(int)) as a thread-safe func (func(sync, int)): it changes n, which the goroutines calling it would share"
	fmt.Println(n)
}

// a local literal calling another local closure that captures a cell
func nestedCell() {
	c := counter{cell(1)}
	get := func() int { return c.Get() }
	f := func(i int) { _ = get() + i }
	parallel(2, f) // ERROR send "it calls get, and it captures c (type counter): it contains a cell[int]"
}

// a method value through a borrowed interface
func ifaceMethodValue(g ref[getter]) {
	f := func(i int) {}
	parallel(1, f) // a local bound once to a literal with no captures: accepted
	h := g.Get
	parallel(2, func(i int) { _ = h() }) // ERROR send "it calls h, and it captures g (type ref[getter]): it holds a borrowed interface"
}

// a recursive closure (0032 decision 3) that writes its capture
func recursiveWrites() {
	n := 0
	var f func(sync, i int)
	f = func(i int) { // ERROR send "cannot use this function literal as a thread-safe func (func(sync, int)): it changes n"
		n++
		if i > 0 {
			f(i - 1)
		}
	}
	parallel(2, f)
}

// the captured variable stays borrowed while the thread-safe value lives
func capturedWhileLive() {
	x := 1
	var h func(sync, i int) = func(i int) { _ = x + i }
	x = 5 // ERROR borrow "cannot assign to x because it is borrowed"
	h(1)
}

func main() {}
