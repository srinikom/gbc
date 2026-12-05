//go:build gbc

package main

// Boxes of borrowing structs (docs/design/0052-owning-struct-fields.md
// decision 5): *S[a] is allowed where S[a] is and nowhere else. Type
// errors (the borrow checker's cases are in borrow_boxes.go).

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
}

func newCur[a lifetime](b view[byte, a]) *Cur[a] { return &Cur[a]{src: b} }

func (c mut[Cur[a]]) next() byte {
	v := c.src[c.pos]
	c.pos++
	return v
}

type Plain struct {
	c *Cur // ERROR unsupported "cannot be stored in a struct field"
}

type Outer[a lifetime] struct {
	c *Cur // ERROR type "field of borrowing type *Cur must name its lifetimes"
}

var g *Cur // ERROR lifetime "package-level variable g cannot hold a borrow"

func containers(b view[byte]) {
	xs := []*Cur{}          // ERROR unsupported "cannot be stored in a slice or array"
	m := map[int]*Cur{}     // ERROR unsupported "cannot be stored in a map"
	var x any = newCur(b)   // ERROR lifetime "its value borrows, and an owned interface value cannot hold borrowed data"
	y := any(newCur(b))     // ERROR lifetime "its value borrows, and an owned interface value cannot hold borrowed data"
	var e error = newCur(b) // ERROR lifetime "its value borrows, and an owned interface value cannot hold borrowed data"
	_, _, _, _, _ = xs, m, x, y, e
}

func goroutine(b view[byte]) {
	c := newCur(b)
	go func() { _ = c.next() }() // ERROR lifetime "owning closure cannot capture c (type *Cur[a])"
}

func owning(b view[byte]) *func() byte {
	c := newCur(b)
	return &func() byte { return c.next() } // ERROR lifetime "owning closure cannot capture c (type *Cur[a])"
}

func keep[T any](x T) T { return x }

func typeArg(b view[byte]) {
	_ = keep(newCur(b))  // ERROR type "type arguments must be owned types"
	_ = clone(newCur(b)) // ERROR type "cannot clone value of type *Cur[a]"
}

func main() {}
