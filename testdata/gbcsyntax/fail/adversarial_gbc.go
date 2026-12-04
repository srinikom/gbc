//go:build gbc

package main

// Split from fail/adversarial.go (M53 T6): soundness regression cases
// that need GBC syntax. A reference variable declared before it is
// assigned (var r ref[T]) has no Go form: a local *T declared without a
// value is an owning pointer in Go input, and a borrow cannot be assigned
// to it later. A cell (cell(0), ref[cell[int]]) without rc has no Go
// form either.

import "sync"

func id(r ref[[]int]) ref[[]int] { return r }

func loopScoped() {
	var r ref[int]
	for i := 0; i < 3; i++ {
		x := i
		r = &x // ERROR lifetime "x does not live long enough"
	}
	println(*r) // ERROR init "use of possibly uninitialized r"
}

func outlivesThroughIdentity() {
	var out ref[[]int]
	{
		v := []int{1}
		out = id(&v) // ERROR lifetime "v does not live long enough"
	}
	println(len(*out))
}

func conditionalBorrowThenMove() {
	s := "abc"
	var r ref[string]
	if len(s) > 1 {
		r = &s
	}
	t := s // ERROR borrow "cannot move out of s because it is borrowed"
	if len(t) > 0 {
		println(*r) // ERROR init "use of possibly uninitialized r"
	}
}

// a closure that shares a cell, moved into a goroutine, while the
// spawning function borrows the cell: unsynchronized borrow flags (0032
// T4; accepted before M37)
func closureCellToGoroutine() {
	c := cell(0)
	f := func() int {
		g := c.Borrow()
		v := *g
		g.Release()
		return v
	}
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f, which captures c (type cell[int])"
	g := c.BorrowMut()
	*g = 5
	g.Release()
	wg.Wait()
}

// an opaque func value moved into a goroutine while the cell it shares
// is borrowed by the spawning thread: unsynchronized borrow flags
// (accepted before the wg.Go func-value fix)
func funcParamCellToGoroutine(f func() int, c ref[cell[int]]) {
	var wg sync.WaitGroup
	wg.Go(func() { println(f()) }) // ERROR send "the goroutine cannot call f (type func() int): its captures are not known here"
	g := c.BorrowMut()
	*g = 1
	g.Release()
	wg.Wait()
}

func main() {}
