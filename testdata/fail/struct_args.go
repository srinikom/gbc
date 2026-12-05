package main

// Borrowing structs across functions (M68 T2,
// docs/design/0052-owning-struct-fields.md decision 3): a struct
// returned by a function keeps its argument borrowed, one built from a
// local cannot be returned, a buffer stored through a *S parameter must
// outlive the struct, and a local box keeps its buffer borrowed.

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

func reset(c *cursor, src []byte) { c.src = src[1:] }

func resultKeepsArg() {
	buf := []byte{1, 2, 3}
	c := newCursor(buf)
	buf[0] = 9 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	println(c.next())
}

func leak() *cursor {
	b := []byte{1, 2}
	return &cursor{src: b[:]} // ERROR lifetime "cannot return a reference to local variable b"
}

func resetOutlives() {
	buf := []byte{1, 2, 3}
	c := newCursor(buf)
	{
		other := []byte{4, 5, 6}
		reset(c, other) // ERROR lifetime "other does not live long enough"
	}
	println(c.next())
}

func localBoxKeepsBuf() {
	buf := []byte{1, 2, 3}
	d := &cursor{src: buf[1:]}
	buf = append(buf, 4) // ERROR borrow "cannot assign to buf because it is borrowed"
	println(d.next(), len(buf))
}

func main() {}
