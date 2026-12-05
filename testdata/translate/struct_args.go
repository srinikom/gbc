package main

// Borrowing structs across functions (M68 T2,
// docs/design/0052-owning-struct-fields.md decision 3): a constructor
// returning *cursor from a sub-slice of its parameter, functions taking
// *cursor and cursor, a local box used through methods and passed on, a
// function returning a cursor by value, and a function storing its slice
// parameter into a *cursor parameter's field.

import "fmt"

type cursor struct {
	src []byte
	pos int
}

func newCursor(src []byte, skip int) *cursor {
	return &cursor{src: src[skip:]}
}

func (c *cursor) next() byte {
	b := c.src[c.pos]
	c.pos++
	return b
}

func (c *cursor) more() bool { return c.pos < len(c.src) }

func sum(c *cursor) int {
	s := 0
	for c.more() {
		s += int(c.next())
	}
	return s
}

func remaining(c cursor) int { return len(c.src) - c.pos }

func rewind(c *cursor) { c.pos = 0 }

func reset(c *cursor, src []byte) {
	c.src = src[1:]
	c.pos = 0
}

func tail(c cursor) cursor {
	return cursor{src: c.src[c.pos:]}
}

func decode(b []byte) int {
	d := &cursor{src: b[1:]}
	d.next()
	fmt.Println("left", remaining(*d))
	return sum(d)
}

func main() {
	buf := []byte{1, 2, 3, 4, 5}
	c := newCursor(buf, 1)
	fmt.Println(c.next(), remaining(*c))
	t := tail(*c)
	fmt.Println(sum(&t), t.pos)
	fmt.Println(sum(c))
	rewind(c)
	fmt.Println(sum(c))
	other := []byte{9, 8, 7}
	reset(c, other)
	fmt.Println(sum(c))
	fmt.Println(decode(buf))
}
