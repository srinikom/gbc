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

// a cell holder (Send, not Sync) lent as mut[I], converted to ref[I],
// and called by a goroutine through a method value: the 2026-11-22
// lending rule did not check mut[I] -> ref[I], and the wg.Go walk saw
// only the receiver's interface type (raced under ThreadSanitizer;
// rejected since M44, 0051; the direct capture is in iface_borrow_send.go)
type advCellGetter struct{ c cell[int] }

func (x ref[advCellGetter]) Get() int {
	m := x.c.BorrowMut()
	*m++
	return *m
}

type advGetter interface{ Get() int }

func mutIfaceToRefIfaceShared() {
	v := advCellGetter{cell(0)}
	var m mut[advGetter] = mut(v)
	var r ref[advGetter] = m
	f := r.Get
	var wg sync.WaitGroup
	wg.Go(func() { _ = f() }) // ERROR send "the goroutine cannot call f, which captures r (type ref[advGetter]): it holds a borrowed interface"
	_ = r.Get()
	wg.Wait()
}

// ---- per-field lifetimes (M55, docs/design/0049-per-field-lifetimes.md) ----
// Each position of a struct with two lifetimes lends only its own
// loans; these are the use-after-free neighbours of that precision.

type LPair[a, b lifetime] struct {
	k view[byte, a]
	v view[byte, b]
}

func (p ref[LPair[a, b]]) K() view[byte, a] { return p.k }

func (p ref[LPair[a, b]]) V() view[byte, b] { return p.v }

func (p mut[LPair[a, a]]) Swap() { p.k, p.v = p.v, p.k }

func lsetK[a, b lifetime](p mut[LPair[a, b]], x view[byte, a]) { p.k = x }

type LOuter[a, b lifetime] struct {
	p LPair[b, a]
	x view[byte, a]
}

func (o ref[LOuter[a, b]]) Inner() view[byte, b] { return o.p.k }

// a field assigned from the other lifetime's field carries its loans
func crossFieldAssign() {
	keys := []byte("k")
	var k view[byte]
	{
		vals := []byte("v")
		p := LPair{k: keys[:], v: vals[:]} // ERROR lifetime "vals does not live long enough"
		p.k = p.v
		k = p.K()
	}
	println(len(k))
}

// a moved struct keeps both sets
func movedWhole() {
	keys := []byte("k")
	var q LPair
	{
		vals := []byte("v")
		p := LPair{k: keys[:], v: vals[:]} // ERROR lifetime "vals does not live long enough"
		q = p
	}
	println(len(q.V()))
}

// a reborrow's inner sets are the struct's
func reborrowedWhole() {
	keys := []byte("k")
	var v view[byte]
	{
		vals := []byte("v")
		p := LPair{k: keys[:], v: vals[:]} // ERROR lifetime "vals does not live long enough"
		r := &p
		v = r.V()
	}
	println(len(v))
}

// copying into a variable whose lifetimes are exchanged keeps positions
func exchangedCopy[a, b lifetime](p LPair[a, b]) view[byte, b] {
	var q LPair[b, a] = p
	return q.k // ERROR lifetime "cannot return a value borrowing from lifetime a: the result type only allows lifetime b"
}

// a method on mut[LPair[a, a]] may exchange the fields: the caller
// merges their sets
func sameLifetimeSwap() {
	x := []byte("x")
	var k view[byte]
	{
		y := []byte("y")
		q := LPair{k: x[:], v: y[:]} // ERROR lifetime "y does not live long enough"
		q.Swap()
		k = q.K()
	}
	println(len(k))
}

// a store through a reference to a nested pair reaches the outer value
func storeThroughFieldRef() {
	keys := []byte("k")
	o := LOuter{p: LPair{k: keys[:], v: keys[:]}, x: keys[:]}
	{
		vals := []byte("v")
		r := mut(o.p)
		r.k = vals[:] // ERROR lifetime "vals does not live long enough"
	}
	println(len(o.Inner()))
}

// a store through a call adds to the position of its lifetime
func storeThroughCall() {
	keys := []byte("k")
	p := LPair{k: keys[:], v: keys[:]}
	{
		vals := []byte("v")
		lsetK(mut(p), vals[:]) // ERROR lifetime "vals does not live long enough"
	}
	println(len(p.K()))
}

func main() {}
