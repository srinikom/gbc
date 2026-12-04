package main

// Recursive closures (docs/design/0032-shared-closures.md decision 3): a
// self-call uses the closure's captured variables as the closure does,
// so no conflicting loan may be live across it.

import "fmt"

// a mutable capture borrowed across a self-call: the inner call writes
// total while r still points at it
func loanAcross() {
	total := 0
	var walk func(n int)
	walk = func(n int) {
		r := &total
		if n > 0 {
			walk(n - 1) // ERROR borrow "cannot call walk while total is borrowed (walk captures it mutably)"
		}
		*r++
	}
	walk(3)
}

// the closure keeps its shared captures borrowed while it is live
func readAcross() {
	k := 0
	var f func(n int) int
	f = func(n int) int {
		if n == 0 {
			return k
		}
		return f(n-1) + 1
	}
	r := &k // ERROR borrow "cannot borrow k as mutable because it is also borrowed as shared"
	fmt.Println(f(2))
	*r = 1
}

// a capture moved in the body: the closure may run again (here, through
// its own self-call)
func moveAcross() {
	s := "x"
	var f func(n int) int
	f = func(n int) int {
		if n == 0 {
			return len(s)
		}
		//gbc:move
		t := s // ERROR move "cannot move captured variable s out of a borrowing closure"
		return f(n-1) + len(t)
	}
	fmt.Println(f(1))
}

func main() {}
