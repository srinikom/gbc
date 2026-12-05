//go:build gbc

package main

// Boxes of borrowing structs (docs/design/0052-owning-struct-fields.md
// decision 5): *S[a] holds the loans of the struct it boxes and is
// allowed where S[a] is: a local, a parameter, a result, a field of a
// borrowing struct. Tags count destructions (normal return, early exit,
// panic); the leak check verifies every box is freed once.

import "fmt"

type Tag struct{ name string }

func (t mut[Tag]) Drop() { fmt.Println("drop", t.name) }

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
	tag Tag
}

func newCur[a lifetime](name string, b view[byte, a]) *Cur[a] {
	return &Cur[a]{src: b, tag: Tag{name}}
}

func (c mut[Cur[a]]) next() byte {
	v := c.src[c.pos]
	c.pos++
	return v
}

// a box parameter: the callee owns and frees it
func drain(c *Cur) int {
	n := 0
	for c.pos < len(c.src) {
		n += int(c.next())
	}
	return n
}

// a box as a field of a borrowing struct
type Parser[a lifetime] struct {
	cur  *Cur[a]
	seen int
}

func (p mut[Parser[a]]) step() byte {
	p.seen++
	return p.cur.next()
}

func early(b view[byte], stop byte) int {
	c := newCur("early", b)
	for c.pos < len(c.src) {
		if v := c.next(); v == stop {
			return int(v)
		}
	}
	return -1
}

func recovering(f func()) {
	defer func() { fmt.Println("recovered:", recover() != nil) }()
	f()
}

func overrun() {
	buf := []byte{1}
	c := newCur("overrun", buf[:])
	c.next()
	c.next() // out of range
	fmt.Println("not reached")
}

func main() {
	buf := []byte{1, 2, 3, 4}
	{
		c := newCur("local", buf[1:])
		fmt.Println(c.next(), c.pos)
		d := c // a box moves
		fmt.Println(d.next(), len(d.src))
	}
	fmt.Println("drained", drain(newCur("param", buf[:])))
	{
		p := Parser{cur: newCur("field", buf[2:])}
		fmt.Println(p.step(), p.step(), p.seen)
	}
	fmt.Println("early", early(buf[:], 2))
	recovering(overrun)
	buf[0] = 9 // no box borrows buf any more
	fmt.Println(buf)
}

// Equivalent Go program (go run prints the same):
//
//	package main
//
//	import "fmt"
//
//	type Tag struct{ name string }
//
//	func (t *Tag) Drop() { fmt.Println("drop", t.name) }
//
//	type Cur struct {
//		src []byte
//		pos int
//		tag Tag
//	}
//
//	func newCur(name string, b []byte) *Cur { return &Cur{src: b, tag: Tag{name}} }
//
//	func (c *Cur) next() byte {
//		v := c.src[c.pos]
//		c.pos++
//		return v
//	}
//
//	func drain(c *Cur) int {
//		defer c.tag.Drop()
//		n := 0
//		for c.pos < len(c.src) {
//			n += int(c.next())
//		}
//		return n
//	}
//
//	type Parser struct {
//		cur  *Cur
//		seen int
//	}
//
//	func (p *Parser) step() byte {
//		p.seen++
//		return p.cur.next()
//	}
//
//	func early(b []byte, stop byte) int {
//		c := newCur("early", b)
//		defer c.tag.Drop()
//		for c.pos < len(c.src) {
//			if v := c.next(); v == stop {
//				return int(v)
//			}
//		}
//		return -1
//	}
//
//	func recovering(f func()) {
//		defer func() { fmt.Println("recovered:", recover() != nil) }()
//		f()
//	}
//
//	func overrun() {
//		buf := []byte{1}
//		c := newCur("overrun", buf[:])
//		defer c.tag.Drop()
//		c.next()
//		c.next()
//		fmt.Println("not reached")
//	}
//
//	func main() {
//		buf := []byte{1, 2, 3, 4}
//		func() {
//			c := newCur("local", buf[1:])
//			fmt.Println(c.next(), c.pos)
//			d := c
//			defer d.tag.Drop()
//			fmt.Println(d.next(), len(d.src))
//		}()
//		fmt.Println("drained", drain(newCur("param", buf[:])))
//		func() {
//			p := Parser{cur: newCur("field", buf[2:])}
//			defer p.cur.tag.Drop()
//			fmt.Println(p.step(), p.step(), p.seen)
//		}()
//		fmt.Println("early", early(buf[:], 2))
//		recovering(overrun)
//		buf[0] = 9
//		fmt.Println(buf)
//	}
