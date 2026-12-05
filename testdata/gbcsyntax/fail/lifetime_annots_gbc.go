//go:build gbc

package main

// Split from fail/lifetime_annots.go (M53 T6): the callee side, whose
// signatures name lifetimes (results and stores tied to one of several
// parameters: Go input names a lifetime only through //gbc:result or a
// //gbc:lifetime field, and the translator then gives every parameter
// the lifetime its use needs, so these rejections have no Go form); a
// borrowing struct declared without a value (var it Iter: in Go input
// the translator requires its fields set); and results that are
// references of interface methods and closures, which Go func and
// interface types cannot declare.

import "fmt"

type S struct{ N int }

type Iter[a lifetime] struct {
	s view[int, a]
	i int
}

func (it mut[Iter[a]]) Next() (ref[int, a], bool) {
	r := &it.s[it.i]
	it.i++
	return r, true
}

func (it mut[Iter[a]]) Reset(s view[int, a]) { it.s = s }

type Holder[a lifetime] struct{ r ref[int, a] }

type MIter[a lifetime] struct {
	s mutview[int, a]
	i int
}

type Guard[a lifetime] struct{ log mut[[]string, a] }

func (g mut[Guard[a]]) Drop() { *g.log = append(*g.log, "drop") }

func pick[a lifetime](x ref[S, a], y ref[S]) ref[S, a] { return x }

// ---- callee side ----

func badReturn[a lifetime](x ref[int, a], y ref[int]) ref[int, a] {
	return y // ERROR lifetime "cannot return a value borrowing from parameter y: the result type only allows lifetime a"
}

func badReturn2[a, b lifetime](x ref[int, a], y ref[int, b]) Holder[a] {
	return Holder[a]{r: y} // ERROR lifetime "borrowing from lifetime b"
}

func badReturnLocal[a lifetime](xs view[int, a]) Iter[a] {
	ys := []int{1}
	return Iter[a]{s: ys[:]} // ERROR lifetime "cannot return a reference to local variable ys"
}

func badSelf[a lifetime](it mut[Iter[a]]) ref[int, a] {
	return &it.i // ERROR lifetime "borrowing from parameter it"
}

func lending[a lifetime](it mut[MIter[a]]) mut[int, a] {
	return mut(it.s[0]) // ERROR lifetime "borrowing from parameter it"
}

func badStore[a lifetime](h mut[Holder[a]], x ref[int]) {
	h.r = x // ERROR lifetime "cannot store a value borrowing from parameter x behind parameter h"
}

func badStoreLocal[a lifetime](h mut[Holder[a]]) {
	y := 5
	h.r = &y // ERROR lifetime "cannot store a reference to local variable y behind parameter h"
}

func badStoreElided(it mut[Iter], s view[int]) {
	it.s = s // ERROR lifetime "behind parameter it"
}

func (it mut[Iter[a]]) badReset() {
	xs := []int{1}
	it.Reset(xs[:]) // ERROR lifetime "cannot store a reference to local variable xs behind parameter it"
}

func badClosureStore[a lifetime](h mut[Holder[a]]) {
	f := func(x ref[int]) { h.r = x } // ERROR lifetime "behind captured variable h"
	z := 1
	f(&z)
}

func badTuple[a lifetime](x ref[int, a]) (ref[int, a], ref[int, a]) {
	y := 1
	return x, &y // ERROR lifetime "cannot return a reference to local variable y"
}

// ---- caller side ----

func structOutlives() {
	var it Iter
	{
		xs := []int{1}
		it = Iter{s: xs[:]} // ERROR lifetime "xs does not live long enough"
	}
	it.Next()
}

func dropOrder() {
	var g Guard
	var log []string
	g = Guard{log: mut(log)} // ERROR lifetime "log does not live long enough"
}

type Getter interface{ Get() ref[int] }

type Cell struct{ v int }

func (c ref[Cell]) Get() ref[int] { return &c.v }

func ifaceResult() {
	c := Cell{v: 3}
	var g ref[Getter] = &c
	r := g.Get()
	c.v = 5 // ERROR borrow "cannot assign to c.v because it is borrowed"
	fmt.Println(*r)
}

func closureResult() {
	c := 1
	h := func() ref[int] { return &c }
	r := h()
	c = 2 // ERROR borrow "cannot assign to c because it is borrowed"
	fmt.Println(*r)
}

func closureResultTwice() {
	c := 1
	h := func() ref[int] { // captures c exclusively: calls are exclusive (0032)
		c++
		return &c
	}
	r := h()
	r2 := h() // ERROR borrow "cannot borrow h as mutable more than once at a time"
	fmt.Println(*r, *r2)
}

func main() {}
