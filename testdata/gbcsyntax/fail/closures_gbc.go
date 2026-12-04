//go:build gbc

package main

// Split from fail/closures.go (M53 T6). In Go input a closure is owning
// only when it escapes (no &func), a returned literal copies its
// captures (exact clones), and a func value behind a shared
// reference (ref[*func()]) has no Go form.

import "fmt"

type Res struct{ Name string }

func (r mut[Res]) Drop() {}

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

func callThroughShared(r ref[*func()]) {
	(*r)() // ERROR mutability "cannot call *r through a shared reference"
}

// a returned literal copies Copy captures (0034 decision 1); an owned
// local stays borrowed
func returnBorrowing() func() {
	x := "local"
	return func() { fmt.Println(x) } // ERROR lifetime "cannot return a reference to local variable x"
}

func main() {}
