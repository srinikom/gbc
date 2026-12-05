//go:build gbc

package main

// Boxes of borrowing structs (docs/design/0052-owning-struct-fields.md
// decision 5): a box keeps its struct's loans. Its buffer stays borrowed
// while it lives, and it cannot outlive the buffer, as a field either.

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
}

type MCur[a lifetime] struct {
	dst mutview[byte, a]
}

type Outer[a lifetime] struct {
	c *Cur[a]
}

func newCur[a lifetime](b view[byte, a]) *Cur[a] { return &Cur[a]{src: b} }

func (c mut[Cur[a]]) next() byte {
	v := c.src[c.pos]
	c.pos++
	return v
}

func bufWritten() byte {
	buf := []byte{1, 2}
	c := newCur(buf[:])
	buf[0] = 5 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return c.next()
}

func outlives() *Cur {
	buf := []byte{1, 2}
	return newCur(buf[:]) // ERROR lifetime "cannot return a reference to local variable buf"
}

// a box moved into a field keeps the buffer borrowed
func fieldOutlives() byte {
	var o Outer
	{
		buf := []byte{1}
		o = Outer{c: newCur(buf[:])} // ERROR lifetime "buf does not live long enough"
	}
	return o.c.next()
}

// a copy of the struct read out of the box keeps the loans
func derefCopy() byte {
	buf := []byte{1, 2}
	c := newCur(buf[:])
	d := *c
	buf[0] = 5 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return d.src[0]
}

// a mutable box: the buffer is exclusively borrowed
func mutBox() byte {
	buf := []byte{1, 2}
	m := &MCur{dst: mut(buf[:])}
	x := buf[0] // ERROR borrow "cannot use buf"
	m.dst[0] = 3
	return x
}

// a moved box
func movedBox(b view[byte]) byte {
	c := newCur(b)
	d := c
	return c.next() + d.next() // ERROR move "use of moved value: c"
}

func main() {}
