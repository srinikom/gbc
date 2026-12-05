package main

// Borrowing structs across functions that stay rejected (M68 T2,
// docs/design/0052-owning-struct-fields.md decision 3): GBC holds a
// value where Go holds *S, so a copy of the pointer, a comparison, or a
// value result used other than through one variable would not share
// Go's state. Each case of another kind uses its own struct type.

import "fmt"

type cursor struct {
	src []byte
	pos int
}

func newCursor(src []byte) *cursor { return &cursor{src: src[1:]} }

func (c *cursor) next() byte {
	b := c.src[c.pos]
	c.pos++
	return b
}

func use(c *cursor) int { return int(c.next()) }

// A *S parameter returned: no reference results of borrowing structs.
type Keep struct{ src []byte }

func keep(k *Keep) *Keep { return k } // CANNOT "Keep borrows and cannot be passed to or returned from a function"

// Boxes in a slice.
type Elem struct{ src []byte }

func main() {
	buf := []byte{1, 2, 3}
	c := newCursor(buf)
	d := c // CANNOT "c holds a cursor by value in GBC (cursor borrows), where Go holds a pointer"
	d.next()
	fmt.Println(c.next())

	fmt.Println(use(newCursor(buf))) // CANNOT "newCursor returns a cursor by value in GBC (cursor borrows): keep its result in one variable"

	b := &cursor{src: buf[:]}
	if b == c { // CANNOT "b holds a cursor by value in GBC" // CANNOT "c holds a cursor by value in GBC"
		fmt.Println("same")
	}
	fmt.Println(use(b))

	k := Keep{src: buf[1:]}
	fmt.Println(len(keep(&k).src))

	e := &Elem{src: buf[:]}
	es := []*Elem{e} // CANNOT "Elem borrows and cannot be used as a type here"
	fmt.Println(len(es))
}
