package main

import "fmt"

// Ownership errors for interfaces (docs/design/0005-interfaces.md):
// borrowed interfaces and assertions hold loans; owned interfaces move.
// References to locals that outlive them and a mutable type switch:
// gbcsyntax/fail/interfaces_gbc.go.

type Shape interface {
	Area() float64
	//gbc:mut
	Scale(f float64)
}

type Circle struct{ R float64 }

func (c *Circle) Area() float64   { return c.R }
func (c *Circle) Scale(f float64) { c.R *= f }

func writeWhileBorrowed() {
	c := Circle{1}
	r := &c
	c.R = 2 // ERROR borrow "cannot assign to c.R because it is borrowed"
	fmt.Println(r.Area())
}

func useAfterBoxMoved() {
	o := &Circle{2}
	//gbc:move
	var s Shape = o
	fmt.Println(o.R) // ERROR move "use of moved value: o"
	_ = s
}

func reassignWhileAsserted() {
	var s Shape = &Circle{3}
	k := s.(*Circle)
	s = &Circle{4} // ERROR borrow "cannot assign to s because it is borrowed"
	fmt.Println(k.R)
}

func useAfterIfaceMoved() {
	var s Shape = &Circle{1}
	//gbc:move
	g := s
	s.Scale(2) // ERROR move "use of moved value: s"
	_ = g
}

func mutateWhileShared() {
	var s Shape = &Circle{1}
	look := func() { fmt.Println(s.Area()) }
	s.Scale(2) // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	look()
}

func sliceElemWhileBorrowed() {
	shapes := []Shape{&Circle{1}}
	first := func() float64 { return shapes[0].Area() }
	shapes = append(shapes, &Circle{2}) // ERROR borrow "cannot assign to shapes because it is borrowed"
	fmt.Println(first())
}

//gbc:param v=view
func scaleThroughView(v []Shape) {
	v[0].Scale(2) // ERROR mutability "cannot borrow elements of v as mutable: v is a shared view"
}

type Holder struct{ S Shape }

func moveOutOfRef(h *Holder) Shape {
	//gbc:move
	return h.S // ERROR move "cannot move out of h.S, which is behind a reference"
}

func capturedMut() {
	var s Shape = &Circle{1}
	grow := func() { s.Scale(2) }
	fmt.Println(s.Area()) // ERROR borrow "cannot use s because it is mutably borrowed"
	grow()
}

func main() {}
