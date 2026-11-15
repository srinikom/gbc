package main

// Struct embedding (M19): borrows and moves through promoted selectors
// are checked on the explicit path.

type P struct{ X, Y int }

func (p mut[P]) Bump() { p.X++ }

type Q struct {
	P
	Z int
}

type R struct{ id int }

func (r mut[R]) Drop()   {}
func (r ref[R]) ID() int { return r.id }

type Outer struct {
	R
	n int
}

func use(x ref[int]) {}

func conflict() {
	q := Q{}
	y := &q.Y
	q.Bump() // ERROR borrow "cannot borrow q.P as mutable because it is also borrowed as shared"
	use(y)
}

func disjoint() {
	q := Q{}
	y := &q.Y
	z := mut(q.Z) // a sibling of the embedded P: no conflict
	*z = 1
	use(y)
}

func moved() {
	o := Outer{R{1}, 2}
	r := o.R
	_ = o.ID() // ERROR move "o.R"
	_ = r
}

type Span[a lifetime] struct {
	s ref[string, a]
}

type Labeled[a lifetime] struct {
	Span[a]
	n int
}

func escape() Labeled {
	str := "x"
	return Labeled{Span{&str}, 1} // ERROR lifetime "cannot return a reference to local variable str"
}

func main() {
	_ = escape()
	conflict()
	disjoint()
	moved()
}
