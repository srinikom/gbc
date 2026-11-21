package main

// Borrow and lifetime errors with lifetime annotations
// (docs/design/0008-lifetimes.md).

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

func preciseResult() {
	s1 := S{1}
	s2 := S{2}
	r := pick(&s1, &s2)
	s2.N = 3 // ok: r does not borrow s2
	s1.N = 4 // ERROR borrow "cannot assign to s1.N because it is borrowed"
	fmt.Println(r.N)
}

func structOutlives() {
	var it Iter
	{
		xs := []int{1}
		it = Iter{s: xs[:]} // ERROR lifetime "xs does not live long enough"
	}
	it.Next()
}

func sourceWhileIterating() {
	xs := []int{1, 2}
	it := Iter{s: xs[:]}
	xs[0] = 5 // ERROR borrow "cannot assign to xs[_] because it is borrowed"
	it.Next()
}

func elementOutlivesWrite() {
	xs := []int{1, 2}
	it := Iter{s: xs[:]}
	a, _ := it.Next()
	b, _ := it.Next() // ok: the iterator advances while a is live
	xs = nil          // ERROR borrow "cannot assign to xs because it is borrowed"
	fmt.Println(*a, *b)
}

func storedByCall() {
	xs := []int{1, 2}
	it := Iter{s: xs[:]}
	{
		ys := []int{3}
		it.Reset(ys[:]) // ERROR lifetime "ys does not live long enough"
	}
	it.Next()
}

func storedThroughRef() {
	xs := []int{1, 2}
	it := Iter{s: xs[:]}
	p := mut(it)
	ys := []int{3}
	p.Reset(ys[:])
	ys[0] = 1 // ERROR borrow "cannot assign to ys[_] because it is borrowed"
	it.Next()
}

func copiedStruct() {
	x := 1
	h := Holder{r: &x}
	h2 := h
	x = 2 // ERROR borrow "cannot assign to x because it is borrowed"
	fmt.Println(*h2.r)
}

func capturedStruct() {
	x := 1
	h := Holder{r: &x}
	f := func() int { return *h.r }
	x = 2 // ERROR borrow "cannot assign to x because it is borrowed"
	fmt.Println(f())
}

func splitOverlap() {
	xs := []int{1, 2, 3}
	lo, hi := split(mut(xs[:]), 1)
	xs[0] = 9 // ERROR borrow "cannot assign to xs[_] because it is borrowed"
	lo[0] = hi[0]
}

func splitReborrow() {
	xs := []int{1, 2, 3}
	v := mut(xs[:])
	lo, hi := split(v, 1)
	v[0] = 1 // ERROR borrow "cannot assign to v[_] because it is borrowed"
	lo[0] = hi[0]
}

func dropUsesBorrow() {
	var log []string
	g := Guard{log: mut(log)}
	fmt.Println(log) // ERROR borrow "cannot use log because it is mutably borrowed"
	_ = g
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
