//go:build gbc

package main

// fmt function values (docs/design/0032-shared-closures.md decision 5):
// an argument is borrowed (shared) for the call, so the usual loan rules
// apply to it.

import "fmt"

// not while it is mutably borrowed
func conflict() {
	p := fmt.Println
	s := []int{1}
	m := mut(s)
	p(s) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
	m[0] = 2
}

// a moved value cannot be printed
func moved() {
	p := fmt.Println
	s := []int{1}
	t := s
	p(s) // ERROR move "use of moved value: s"
	p(t)
}

// an implicitly borrowed argument does not outlive the statement: a
// callee returning one of them gives a reference to a temporary
func keep(a ...ref[any]) ref[any] { return a[0] }

func label() string { return "temp" }

func escape() {
	v := keep(label()) // ERROR lifetime "temporary value dropped while borrowed"
	fmt.Println(v)
	x := 4
	y := keep(x) // ERROR lifetime "temporary value dropped while borrowed"
	x = 5        // ERROR borrow "cannot assign to x because it is borrowed"
	fmt.Println(y)
}

func main() {
	escape()
	conflict()
	moved()
}
