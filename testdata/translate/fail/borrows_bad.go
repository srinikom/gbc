// //gbc:borrows misuse (M48 T14): a constructor result copied or passed
// on (Go shares the pointer, GBC would copy the value), and a struct
// that never stores borrowed data.
package main

import "fmt"

//gbc:borrows
type Cursor struct {
	src []byte
	pos int
}

func NewCursor(src []byte) *Cursor { return &Cursor{src: src} }

func (c *Cursor) Next() byte {
	c.pos++
	return c.src[c.pos-1]
}

//gbc:borrows // CANNOT "//gbc:borrows: Buffer never stores borrowed data"
type Buffer struct {
	data []byte
}

func main() {
	in := []byte("abc")
	c := NewCursor(in)
	d := c // CANNOT "NewCursor returns a Cursor by value in GBC (Cursor is //gbc:borrows): keep its result in one variable"
	fmt.Println(c.Next(), d.Next())
	fmt.Println(NewCursor(in).Next())
	b := Buffer{data: make([]byte, 4)}
	fmt.Println(len(b.data))
}
