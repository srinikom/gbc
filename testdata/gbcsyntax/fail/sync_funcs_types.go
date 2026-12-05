//go:build gbc

package main

// Thread-safe function values (docs/design/0048-func-type-directives.md
// decision 3), the conversions the type checker rejects: values whose
// environment cannot be inspected, method values using their receiver
// exclusively or borrowing one that is not Sync, and owning closures.
// The environment checks: sync_funcs.go.

import (
	"fmt"
	"sync"
)

type counter struct{ c cell[int] }

func (x ref[counter]) Get() int { return *x.c.Borrow() }

type num struct{ n int }

func (x mut[num]) Bump(i int) { x.n += i }

type getter interface{ Get() int }

func parallel(n int, work func(sync, i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

func ownWork() *func(i int) {
	return &func(i int) { fmt.Println(i) }
}

func pick(f func(i int)) func(i int) { return f }

// an owning closure may update its environment on every call
func owning() {
	w := ownWork()
	parallel(2, w) // ERROR send "cannot use w (type *func(int)) as type func(sync, int) in argument to parallel: an owning closure may update its environment on every call"
}

// a call result: its environment is unknown
func callResult(cb func(i int)) {
	parallel(2, pick(cb)) // ERROR send "as type func(sync, int) in argument to parallel: its captures are not known here"
}

// a method value that uses its receiver exclusively
func mutMethodValue() {
	v := num{1}
	parallel(2, v.Bump) // ERROR send "cannot use v.Bump (type func(int)) as type func(sync, int) in argument to parallel: the method value uses its receiver exclusively"
}

// a method value of a receiver that is not Sync
func cellMethodValue() {
	c := counter{cell(1)}
	var get func(sync) int = c.Get // ERROR send "its receiver c (type counter) is not safe to share between goroutines: it contains a cell[int]"
	_ = get
}

// a method value through a borrowed interface (0051)
func ifaceMethodValue(g ref[getter]) {
	var k func(sync) int = g.Get // ERROR send "its receiver g (type ref[getter]) is not safe to share between goroutines: it holds a borrowed interface"
	_ = k
}

// owning closures cannot be thread-safe yet
var stored *func(sync, i int) // ERROR unsupported "*func(sync, int): an owning closure cannot be thread-safe yet"

func main() {}
