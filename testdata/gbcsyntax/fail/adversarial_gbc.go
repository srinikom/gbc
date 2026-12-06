//go:build gbc

package main

// Split from fail/adversarial.go (M53 T6): soundness regression cases
// that need GBC syntax. A cell (cell(0), ref[cell[int]]) without rc has
// no Go form. (References declared before they are assigned have one
// since M60: their cases are in fail/adversarial.go.)

import "sync"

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

// Maybe-owned fields (0052 decision 4b, M68 T4).
type mbuf[a lifetime] struct{ b mutmaybe[byte, a] }

func (m mut[mbuf[a]]) reset()           { m.b = make([]byte, 1) }
func (m ref[mbuf[a]]) head() view[byte] { return m.b[:1] }

// a view read from an owned maybe field, then the field reassigned: the
// owned storage would be freed under the view
func maybeReassignUAF() byte {
	m := mbuf{b: make([]byte, 4)}
	v := m.b[1:]
	m.b = make([]byte, 1) // ERROR borrow "cannot assign to m.b because it is borrowed"
	return v[0]
}

// the same through methods: the view returned by head borrows m
func maybeMethodUAF() byte {
	m := mbuf{b: make([]byte, 4)}
	v := m.head()
	m.reset() // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
	return v[0]
}

// a copy of a struct holding an owned maybe field: both would free it
func maybeDoubleFree(p ref[mbuf]) {
	q := *p // ERROR move "cannot move out of"
	_ = q
}

// a box of a borrowing struct (0052 decision 5) keeps its buffer
// borrowed: the buffer moved away (and freed) while the box lives
type bcur[a lifetime] struct{ src view[byte, a] }

func boxUAF() byte {
	buf := []byte{1, 2}
	c := &bcur{src: buf[:]}
	sink(buf) // ERROR borrow "cannot move out of buf because it is borrowed"
	return c.src[0]
}

func sink(b []byte) {}

// a box of a borrowing struct escaping its buffer through a mutable
// parameter's field
type bhold[a lifetime] struct{ c *bcur[a] }

func boxEscape[a lifetime](h mut[bhold[a]]) {
	buf := []byte{1}
	h.c = &bcur[a]{src: buf[:]} // ERROR lifetime "cannot store a reference to local variable buf behind parameter h"
}

// a box of a borrowing struct whose Drop reads its view: destroying the
// box at the end of its scope uses the buffer, which was moved away
// (and freed) after the box's last use (0052 decision 5, M68 T7)
type dcur[a lifetime] struct{ src view[byte, a] }

func (d mut[dcur[a]]) Drop() { println(d.src[0]) }

func (d ref[dcur[a]]) Len() int { return len(d.src) }

func boxDropUAF() int {
	buf := []byte{1, 2}
	c := &dcur{src: buf[:]}
	n := c.Len()
	sink(buf) // ERROR borrow "cannot move out of buf because it is borrowed"
	return n
}

// Interface values carrying a lifetime (0052 decision 6, M68 T7).
type lener interface{ Len() int }

// the same through an I[a]: its dynamic type may have a Drop
func ifaceDropUAF() int {
	buf := []byte{1, 2}
	var r lener[_] = &dcur{src: buf[:]}
	n := r.Len()
	sink(buf) // ERROR borrow "cannot move out of buf because it is borrowed"
	return n
}

// a type assertion lends the dynamic value: replacing the interface
// value would free it under the reference
func ifaceAssertUAF() int {
	buf := []byte{1, 2}
	var r lener[_] = &bcur{src: buf[:]}
	c := r.(*bcur)
	r = nil // ERROR borrow "cannot assign to r because it is borrowed"
	return len(c.src)
}

func (b ref[bcur[a]]) Len() int { return len(b.src) }

// an I[a] escaping its buffer through a mutable parameter's field
type ihold[a lifetime] struct{ r lener[a] }

func ifaceEscape[a lifetime](h mut[ihold[a]]) {
	buf := []byte{1}
	h.r = &bcur[a]{src: buf[:]} // ERROR lifetime "cannot store a reference to local variable buf behind parameter h"
}

// a nil-able receiver tested, then set to nil by a closure that
// captured it exclusively: the test no longer holds (0058 decision 3)
type nnode struct{ v int }

func (n ref[nnode, nil]) nilAfterClosure() int {
	if n == nil {
		return 0
	}
	clear := func() { n = nil }
	clear()
	return n.v // ERROR borrow "n may be nil here"
}

// a test kept in a boolean overwritten through a borrow before the use
func (n ref[nnode, nil]) staleCondition() int {
	ok := n != nil
	q := mut(ok)
	*q = true
	if ok {
		return n.v // ERROR borrow "n may be nil here"
	}
	return 0
}

func main() {}
