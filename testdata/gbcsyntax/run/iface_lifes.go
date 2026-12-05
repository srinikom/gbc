//go:build gbc

package main

// Interface values carrying a lifetime
// (docs/design/0052-owning-struct-fields.md decision 6): I[a] is an
// owned interface value whose dynamic value may borrow for a, made from
// a box of a borrowing struct (or a lifetime-free I). Method calls
// dispatch as for I; a type assertion lends the struct with every
// lifetime position a; the value holds its loans like the struct. Tags
// count destructions (normal return, early exit, panic); the leak check
// verifies every dynamic value is freed once.

import "fmt"

type Tag struct{ name string }

func (t mut[Tag]) Drop() { fmt.Println("drop", t.name) }

type Reader interface {
	Next(mut) byte
	Left() int
}

type Cur[a lifetime] struct {
	src view[byte, a]
	pos int
	tag Tag
}

func (c mut[Cur[a]]) Next() byte {
	v := c.src[c.pos]
	c.pos++
	return v
}

func (c ref[Cur[a]]) Left() int { return len(c.src) - c.pos }

// an owned reader without borrowed data
type Zeros struct{ n int }

func (z mut[Zeros]) Next() byte {
	z.n--
	return 0
}

func (z ref[Zeros]) Left() int { return z.n }

func open[a lifetime](name string, b view[byte, a]) Reader[a] {
	return &Cur[a]{src: b, tag: Tag{name}}
}

// an elided result borrows the argument
func openTail(name string, b view[byte]) Reader[_] {
	if len(b) == 0 {
		return &Zeros{n: 1}
	}
	return &Cur{src: b[1:], tag: Tag{name}}
}

// a parameter of type I[a]: the callee owns and frees it
func drain[a lifetime](r Reader[a]) int {
	n := 0
	for r.Left() > 0 {
		n += int(r.Next())
	}
	return n
}

// lent as a borrowed interface
func left(r ref[Reader]) int { return r.Left() }

// a type assertion lends ref[Cur[a]]: its view outlives the borrow of r
func rest[a lifetime](r ref[Reader[a]]) view[byte, a] {
	c := r.(*Cur)
	return c.src[c.pos:]
}

// a field of a borrowing struct
type Parser[a lifetime] struct {
	in   Reader[a]
	seen int
}

func (p mut[Parser[a]]) step() byte {
	p.seen++
	return p.in.Next()
}

func early(b view[byte], stop byte) int {
	r := open("early", b)
	for r.Left() > 0 {
		if v := r.Next(); v == stop {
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
	r := open("overrun", buf[:])
	r.Next()
	r.Next() // out of range
	fmt.Println("not reached")
}

func main() {
	buf := []byte{1, 2, 3, 4}
	{
		r := open("local", buf[1:])
		fmt.Println(r.Next(), r.Left(), left(&r))
		fmt.Println(rest(&r))
		switch c := r.(type) {
		case *Zeros:
			fmt.Println("zeros", c.n)
		case *Cur:
			fmt.Println(c.pos, len(c.src))
		}
		var s Reader[_] = r // moves
		fmt.Println(s.Next())
	}
	fmt.Println("drained", drain(openTail("param", buf[:])), drain(openTail("empty", buf[:0])))
	{
		var plain Reader = &Zeros{n: 2}
		var r Reader[_] = plain // a lifetime-free value may borrow for any lifetime
		fmt.Println(drain(r))
	}
	{
		p := Parser{in: open("field", buf[2:])}
		fmt.Println(p.step(), p.step(), p.seen)
	}
	fmt.Println("early", early(buf[:], 2))
	recovering(overrun)
	buf[0] = 9 // no interface value borrows buf any more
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
//	type Reader interface {
//		Next() byte
//		Left() int
//	}
//
//	type Cur struct {
//		src []byte
//		pos int
//		tag Tag
//	}
//
//	func (c *Cur) Next() byte {
//		v := c.src[c.pos]
//		c.pos++
//		return v
//	}
//
//	func (c *Cur) Left() int { return len(c.src) - c.pos }
//
//	type Zeros struct{ n int }
//
//	func (z *Zeros) Next() byte {
//		z.n--
//		return 0
//	}
//
//	func (z *Zeros) Left() int { return z.n }
//
//	func open(name string, b []byte) Reader { return &Cur{src: b, tag: Tag{name}} }
//
//	func openTail(name string, b []byte) Reader {
//		if len(b) == 0 {
//			return &Zeros{n: 1}
//		}
//		return &Cur{src: b[1:], tag: Tag{name}}
//	}
//
//	func drop(r Reader) {
//		if c, ok := r.(*Cur); ok {
//			c.tag.Drop()
//		}
//	}
//
//	func drain(r Reader) int {
//		defer drop(r)
//		n := 0
//		for r.Left() > 0 {
//			n += int(r.Next())
//		}
//		return n
//	}
//
//	func left(r Reader) int { return r.Left() }
//
//	func rest(r Reader) []byte {
//		switch c := r.(type) {
//		case *Cur:
//			return c.src[c.pos:]
//		}
//		return nil
//	}
//
//	type Parser struct {
//		in   Reader
//		seen int
//	}
//
//	func (p *Parser) step() byte {
//		p.seen++
//		return p.in.Next()
//	}
//
//	func early(b []byte, stop byte) int {
//		r := open("early", b)
//		defer drop(r)
//		for r.Left() > 0 {
//			if v := r.Next(); v == stop {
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
//		r := open("overrun", buf[:])
//		defer drop(r)
//		r.Next()
//		r.Next()
//		fmt.Println("not reached")
//	}
//
//	func main() {
//		buf := []byte{1, 2, 3, 4}
//		func() {
//			r := open("local", buf[1:])
//			fmt.Println(r.Next(), r.Left(), left(r))
//			fmt.Println(rest(r))
//			switch c := r.(type) {
//			case *Zeros:
//				fmt.Println("zeros", c.n)
//			case *Cur:
//				fmt.Println(c.pos, len(c.src))
//			}
//			s := r
//			defer drop(s)
//			fmt.Println(s.Next())
//		}()
//		fmt.Println("drained", drain(openTail("param", buf[:])), drain(openTail("empty", buf[:0])))
//		func() {
//			var plain Reader = &Zeros{n: 2}
//			r := plain
//			fmt.Println(drain(r))
//		}()
//		func() {
//			p := Parser{in: open("field", buf[2:])}
//			defer drop(p.in)
//			fmt.Println(p.step(), p.step(), p.seen)
//		}()
//		fmt.Println("early", early(buf[:], 2))
//		recovering(overrun)
//		buf[0] = 9
//		fmt.Println(buf)
//	}
