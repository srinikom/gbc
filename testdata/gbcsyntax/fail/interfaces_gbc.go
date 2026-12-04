//go:build gbc

package main

import "fmt"

// Split from fail/interfaces.go (M53 T6). A reference to a local returned
// or kept past its scope: in Go input &c of a returned or later-assigned
// local makes it a box (Go moves it to the heap), so there is no borrow
// to reject. A type switch whose binding is mutated (switch w :=
// mut(s).(type)): the translator does not infer a mutable binding.
// pick: an assertion result borrowing a parameter (//gbc:result cannot
// name an interface parameter).

type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

type Circle struct{ R float64 }

func (c ref[Circle]) Area() float64   { return c.R }
func (c mut[Circle]) Scale(f float64) { c.R *= f }

func escape() ref[Shape] {
	c := Circle{1}
	return &c // ERROR lifetime "cannot return a reference to local variable c"
}

func pick(s ref[Shape]) ref[Circle] { return s.(Circle) } // ok: borrows from the parameter

func readWhileSwitchMut() {
	var s Shape = &Circle{1}
	switch w := mut(s).(type) {
	case Circle:
		fmt.Println(s.Area()) // ERROR borrow "cannot use s because it is mutably borrowed"
		w.R = 1
	}
}

func outlives() {
	var r ref[Shape]
	{
		d := Circle{1}
		r = &d // ERROR lifetime "d does not live long enough"
	}
	fmt.Println(r.Area())
}

func main() {}
