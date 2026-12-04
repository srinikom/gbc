package main

// Struct embedding (M19): borrows and moves through promoted selectors
// are checked on the explicit path. A borrowing struct embedded in
// another: gbcsyntax/fail/embed_gbc.go.

type P struct{ X, Y int }

func (p *P) Bump() { p.X++ }

type Q struct {
	P
	Z int
}

type R struct{ id int }

//gbc:drop
func (r *R) Drop()   {}
func (r *R) ID() int { return r.id }

type Outer struct {
	R
	n int
}

func use(x *int) {}

func conflict() {
	q := Q{}
	y := &q.Y
	q.Bump() // ERROR borrow "cannot borrow q.P as mutable because it is also borrowed as shared"
	use(y)
}

func disjoint() {
	q := Q{}
	y := &q.Y
	z := &q.Z // a sibling of the embedded P: no conflict
	*z = 1
	use(y)
}

func moved() {
	o := Outer{R{1}, 2}
	//gbc:move
	r := o.R
	_ = o.ID() // ERROR move "o.R"
	_ = r
}

func main() {
	conflict()
	disjoint()
	moved()
}
