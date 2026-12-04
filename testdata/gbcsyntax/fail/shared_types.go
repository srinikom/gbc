//go:build gbc

package main

// Type errors for rc/arc/weak/cell and their Send/Sync rules
// (docs/design/0012-shared-ownership.md).

import "fmt"

type Doc struct {
	title string
	words int
}

func (d mut[Doc]) Grow() { d.words++ }

type Shape interface{ Area() int }

type Sq struct{ s int }

func (q ref[Sq]) Area() int { return q.s * q.s }

func show(r rc[Doc]) {}

func types() {
	var a rc[ref[int]] // ERROR unsupported "cannot be stored in a rc"
	x := 1
	b := rc(&x)  // ERROR unsupported "cannot be stored in a rc"
	w := weak(5) // ERROR type "weak needs an rc[T] handle, not 5"
	ar := arc(Doc{})
	aw := weak(ar) // ERROR type "weak needs an rc[T] handle"
	var c cell[int]
	c.Set(1) // ERROR type "c.Set undefined (type cell[int] has methods Borrow and BorrowMut)"
	var wk weak[int]
	wk.Get() // ERROR type "wk.Get undefined (type weak[int] has methods Upgrade)"
	r := rc(Doc{})
	r.Grow()       // ERROR mutability "cannot call method Doc.Grow with mut receiver through a shared reference r"
	fmt.Println(r) // ERROR type "cannot format r"
	var n rc[int] = nil
	_ = n == r // ERROR type "mismatched types"
	_, _, _, _, _ = a, b, w, aw, wk
}

func sendRules() {
	r := rc(Doc{})
	go show(r) // ERROR send "go statement: argument r (type rc[Doc]) cannot be sent to another goroutine: rc handles are not thread-safe (their counts are not atomic); use arc[T]"
	r2 := rc(1)
	go func() { fmt.Println(*r2) }() // ERROR send "owning closure cannot capture r2 (type rc[int])"
	r3 := rc(1)
	f := &func() int { return *r3 } // ERROR send "owning closure cannot capture r3"
	var ch chan weak[int]           // ERROR send "channel element type weak[int] cannot be sent between goroutines: weak handles are not thread-safe"
	sq := rc(Sq{2})
	var s Shape = &Sq{2}
	_, _, _, _ = f, ch, sq, s
}

type Holder struct {
	shared rc[Sq]
}

func (h ref[Holder]) Area() int { return h.shared.Area() }

func ifaces() {
	var s Shape = &Holder{rc(Sq{3})} // ERROR send "cannot use &Holder{...} (type *Holder) as Shape value in variable declaration: an interface value may be sent to or shared between goroutines, and rc handles are not thread-safe"
	_ = s
}

func main() {}

// a cell behind an owned interface shared through arc by two goroutines:
// interfaces are Sync, so their dynamic values must be (accepted before
// the 2026-11-22 fix)
type cellGetter struct{ c cell[int] }

func (x ref[cellGetter]) Get() int {
	m := x.c.BorrowMut()
	*m++
	return *m
}

type getter interface{ Get() int }

func cellBehindIfaceShared() {
	var g getter = &cellGetter{cell(1)} // ERROR send "an interface value may be sent to or shared between goroutines, and it contains a cell[int]"
	a := arc(g)
	done := make(chan int)
	for i := 0; i < 2; i++ {
		go useGetter(clone(a), clone(done))
	}
	<-done
	<-done
}

func useGetter(b arc[getter], done chan int) {
	_ = b.Get()
	done <- 1
}

// a cell lent as a borrowed interface: ref[getter] counts as Send, so a
// goroutine and its spawner could both use the cell (accepted before the
// 2026-11-22 maintenance fix, and raced)
func cellBehindIfaceRef() {
	v := cellGetter{cell(1)}
	var r ref[getter] = &v // ERROR send "a borrowed interface may be shared between goroutines, and"
	_ = r.Get()
}

type rcGrower struct{ r rc[int] }

func (x mut[rcGrower]) Grow() {}

type grower interface{ Grow(mut) }

// an rc handle lent mutably as an interface could move to another goroutine
func rcBehindIfaceMut() {
	v := rcGrower{rc(1)}
	var m mut[grower] = mut(v) // ERROR send "a borrowed interface may be sent to another goroutine, and rc handles are not thread-safe"
	m.Grow()
}
