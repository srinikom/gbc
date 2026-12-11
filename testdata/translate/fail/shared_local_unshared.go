package main

// B5 without //gbc:shared (docs/design/0073-borrowing-struct-shapes.md
// decision 6, M97 T5): the address of a local of a type that is not
// shared stays a borrow (0025), so a field that also stores owned
// pointers both owns and borrows.

import "fmt"

type context struct{ gen int }

type Tree struct {
	cow *context
}

func New() *Tree { return &Tree{cow: &context{}} }

func (t *Tree) Clone() *Tree { // CANNOT "Tree borrows and cannot be passed to or returned from a function"
	c1, c2 := *t.cow, *t.cow
	out := *t
	t.cow = &c1   // CANNOT "Tree.cow both owns and borrows its pointer"
	out.cow = &c2 // CANNOT "Tree.cow both owns and borrows its pointer"
	return &out
}

func main() {
	t := New()
	t2 := t.Clone()
	fmt.Println(t.cow.gen, t2.cow.gen)
}
