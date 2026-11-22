package main

import "fmt"

// Borrow, move and lifetime errors for closures
// (docs/design/0004-closures.md).

type Res struct{ Name string }

func (r mut[Res]) Drop() {}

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

func moveOutOfBorrowing() {
	name := "x"
	h := func() string { return name } // ERROR move "cannot move captured variable name out of a borrowing closure"
	fmt.Println(h())
}

func moveOutOfOwning() {
	name := "x"
	h := &func() string { return name } // ERROR move "cannot move captured variable name out of an owning closure"
	fmt.Println(h())
}

func usedAfterMovedIn() {
	s := []string{"a"}
	g := &func() { fmt.Println(s) }
	fmt.Println(s) // ERROR move "use of moved value: s"
	g()
}

func dropTypeMovedIn() {
	r := Res{Name: "r"}
	g := &func() { fmt.Println(r.Name) }
	g()
	fmt.Println(r.Name) // ERROR move "use of moved value: r"
}

// recursive closures are accepted since M37 (0032 decision 3), but not
// called before they are assigned
func recursive() {
	var f func()
	f() // ERROR init "use of possibly uninitialized f"
	f = func() { f() }
}

func callThroughShared(r ref[*func()]) {
	(*r)() // ERROR mutability "cannot call *r through a shared reference"
}

// a returned literal copies Copy captures (0034 decision 1); an owned
// local stays borrowed
func returnBorrowing() func() {
	x := "local"
	return func() { fmt.Println(x) } // ERROR lifetime "cannot return a reference to local variable x"
}

func movedFunc() {
	n := 0
	inc := func() { n++ }
	use(inc)
	use(inc) // implicit reborrow: fine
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
	return log
}

func borrowOwnedWhileCalled() {
	h := &func() {}
	f := func() { h() }
	h = nil // ERROR borrow "cannot assign to h because it is borrowed"
	f()
}

func main() {}
