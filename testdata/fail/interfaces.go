package main

import "fmt"

// Ownership errors for interfaces (docs/design/0005-interfaces.md):
// borrowed interfaces and assertions hold loans; owned interfaces move.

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

func writeWhileBorrowed() {
	c := Circle{1}
	var r ref[Shape] = &c
	c.R = 2 // ERROR borrow "cannot assign to c.R because it is borrowed"
	fmt.Println(r.Area())
}

func useAfterBoxMoved() {
	o := &Circle{2}
	var s Shape = o
	fmt.Println(o.R) // ERROR move "use of moved value: o"
	_ = s
}

func reassignWhileAsserted() {
	var s Shape = &Circle{3}
	k := s.(Circle)
	s = &Circle{4} // ERROR borrow "cannot assign to s because it is borrowed"
	fmt.Println(k.R)
}

func useAfterIfaceMoved() {
	var s Shape = &Circle{1}
	g := s
	s.Scale(2) // ERROR move "use of moved value: s"
	_ = g
}

func mutateWhileShared() {
	var s Shape = &Circle{1}
	v := &s
	s.Scale(2) // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	fmt.Println(v.Area())
}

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

func sliceElemWhileBorrowed() {
	shapes := []Shape{&Circle{1}}
	first := &shapes[0]
	shapes = append(shapes, &Circle{2}) // ERROR borrow "cannot assign to shapes because it is borrowed"
	fmt.Println(first.Area())
}

func scaleThroughView(v view[Shape]) {
	v[0].Scale(2) // ERROR mutability "cannot borrow elements of v as mutable: v is a shared view"
}

type Holder struct{ S Shape }

func moveOutOfRef(h ref[Holder]) Shape {
	return h.S // ERROR move "cannot move out of h.S, which is behind a reference"
}

func capturedMut() {
	var s Shape = &Circle{1}
	grow := func() { s.Scale(2) }
	fmt.Println(s.Area()) // ERROR borrow "cannot use s because it is mutably borrowed"
	grow()
}

func main() {}
