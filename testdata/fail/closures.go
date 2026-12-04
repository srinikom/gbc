package main

import "fmt"

// Borrow, move and lifetime errors for closures
// (docs/design/0004-closures.md). Owning closures, moves out of an
// owning closure's captures, returned closures and a closure behind a shared
// reference: gbcsyntax/fail/closures_gbc.go.

func use(f func()) { f() }

func assignWhileCaptured() {
	total := 0
	add := func(x int) { total += x }
	total = 5 // ERROR borrow "cannot assign to total because it is borrowed"
	add(1)
}

func readWhileMutCaptured() {
	n := 0
	inc := func() { n++ }
	fmt.Println(n) // ERROR borrow "cannot use n because it is mutably borrowed"
	inc()
}

func twoMutCaptures() {
	n := 0
	inc := func() { n++ }
	read := func() int { return n } // ERROR borrow "cannot borrow n as shared because it is also borrowed as mutable"
	inc()
	fmt.Println(read())
	inc()
}

func outlivesCapture() {
	var f func()
	{
		x := 1
		f = func() { fmt.Println(x) } // ERROR lifetime "x does not live long enough"
	}
	f()
}

func growthWhileCaptured() {
	s := []int{1}
	f := func() { fmt.Println(len(s)) }
	s = append(s, 2) // ERROR borrow "cannot assign to s because it is borrowed"
	f()
}

func capturedViewKeepsLoan() {
	v := []int{1}
	vw := v[:]
	f := func() { fmt.Println(vw[0]) }
	v = append(v, 1) // ERROR borrow "cannot assign to v because it is borrowed"
	f()
}

// recursive closures are accepted since M37 (0032 decision 3), but not
// called before they are assigned
func recursive() {
	var f func()
	f() // ERROR init "use of possibly uninitialized f"
	f = func() { f() }
}

func movedFunc() {
	n := 0
	inc := func() { n++ }
	use(inc)
	use(inc) // implicit reborrow: fine
	//gbc:move
	g := inc
	inc() // ERROR move "use of moved value: inc"
	g()
}

func both(a func(), b func()) {}

func sameClosureTwice() {
	n := 0
	inc := func() { n++ }
	both(inc, inc) // ERROR borrow "cannot borrow inc as mutable more than once"
}

func deferredSeesMoved() string {
	log := "x"
	defer func() { fmt.Println(log) }() // ERROR move "use of moved value: log"
	//gbc:move
	return log
}

func borrowOwnedWhileCalled() {
	h := func() {}
	f := func() { h() }
	h = func() {} // ERROR borrow "cannot assign to h because it is borrowed"
	f()
}

func moveOutOfBorrowing() {
	name := "x"
	//gbc:move
	h := func() string { return name } // ERROR move "cannot move captured variable name out of a borrowing closure"
	fmt.Println(h())
}

func main() {}
