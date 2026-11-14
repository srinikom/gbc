package main

// Ownership errors for rc/arc/cell (docs/design/0012-shared-ownership.md):
// data shared by handles is read-only, cannot be moved out, and borrows
// of it borrow the handle.

import "fmt"

type Doc struct {
	title string
	words int
}

func (d mut[Doc]) Grow() { d.words++ }

func readOnly() {
	r := rc(Doc{"a", 1})
	r.words = 2        // ERROR mutability "cannot assign to r.words, which is shared by an rc handle (use a cell[T] or mutex[T] inside it for mutable state)"
	*r = Doc{}         // ERROR mutability "cannot assign to *r, which is shared by an rc handle"
	t := take(r.title) // ERROR mutability "cannot take r.title, as it is shared by an rc handle"
	p := mut(r.title)  // ERROR mutability "cannot borrow r.title as mutable, as it is shared by an rc handle"
	a := arc(Doc{"b", 1})
	a.words++ // ERROR mutability "cannot assign to a.words, which is shared by an arc handle"
	fmt.Println(p, t)
}

func moveOut() {
	r := rc(Doc{"a", 1})
	d := *r        // ERROR move "cannot move out of *r, which is shared by an rc handle (other handles may use it; use clone(...))"
	s := r.title   // ERROR move "cannot move out of r.title, which is shared by an rc handle"
	c := clone(*r) // fine: a deep copy
	n := r.words   // fine: Copy
	fmt.Println(d.words, s, c.title, n)
}

func borrowHandle() {
	r := rc(Doc{"a", 1})
	t := &r.title
	r2 := r // ERROR borrow "cannot move out of r because it is borrowed"
	fmt.Println(*t, r2.words)
}

func outlive() ref[string] {
	r := rc(Doc{"a", 1})
	return &r.title // ERROR lifetime "cannot return a reference to local variable r"
}

func useAfterMove() {
	r := rc(Doc{"a", 1})
	keep(r)
	fmt.Println(r.words) // ERROR move "use of moved value: r"
	s := rc(Doc{"b", 2})
	keep(clone(s))
	fmt.Println(s.words)
}

func keep(r rc[Doc]) {}

func cellGuards() {
	c := cell(Doc{"a", 1})
	r := c.Borrow()
	r.words = 3 // ERROR mutability "cannot assign to r.words, which is behind a cell guard (Borrow)"
	w := c.BorrowMut()
	w.words = 4
	w.Grow()
	x := w.title // ERROR move "cannot move out of w.title, which is behind a cell guard (BorrowMut)"
	fmt.Println(x)
	var held ref[int]
	{
		g := c.Borrow()
		held = &g.words // ERROR lifetime "g does not live long enough"
	}
	fmt.Println(*held)
}

func moveCellWhileBorrowed() {
	c := cell(1)
	g := c.Borrow()
	c2 := c // ERROR borrow "cannot move out of c because it is borrowed"
	fmt.Println(*g, *c2.Borrow())
}

func main() {}
