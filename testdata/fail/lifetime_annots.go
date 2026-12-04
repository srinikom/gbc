package main

// Borrow and lifetime errors with lifetime annotations
// (docs/design/0008-lifetimes.md), the caller side: borrowing structs
// (//gbc:borrows), a result borrowing one parameter, split. Signatures
// with named lifetimes and the cases Go cannot write:
// gbcsyntax/fail/lifetime_annots_gbc.go.

import "fmt"

type S struct{ N int }

//gbc:borrows
type Iter struct {
	s []int
	i int
}

func (it *Iter) Next() (*int, bool) {
	r := &it.s[it.i]
	it.i++
	return r, true
}

func (it *Iter) Reset(s []int) { it.s = s }

//gbc:borrows
type Holder struct{ r *int }

//gbc:borrows
type Guard struct{ log *[]string }

//gbc:drop
func (g *Guard) Drop() { *g.log = append(*g.log, "drop") }

//gbc:result borrows(x)
func pick(x *S, y *S) *S { return x }

func preciseResult() {
	s1 := S{1}
	s2 := S{2}
	r := pick(&s1, &s2)
	s2.N = 3 // ok: r does not borrow s2
	s1.N = 4 // ERROR borrow "cannot assign to s1.N because it is borrowed"
	fmt.Println(r.N)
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
	p := &it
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
	lo, hi := xs[:1], xs[1:]
	xs[0] = 9 // ERROR borrow "cannot assign to xs[_] because it is borrowed"
	lo[0] = hi[0]
}

func splitReborrow() {
	xs := []int{1, 2, 3}
	v := xs[:]
	lo, hi := v[:1], v[1:]
	v[0] = 1 // ERROR borrow "cannot assign to v[_] because it is borrowed"
	lo[0] = hi[0]
}

func dropUsesBorrow() {
	var log []string
	g := Guard{log: &log}
	fmt.Println(log) // ERROR borrow "cannot use log because it is mutably borrowed"
	fmt.Println(len(*g.log))
}

func main() {}
