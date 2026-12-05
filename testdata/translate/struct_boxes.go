package main

// Box fields (M68 T6, docs/design/0052-owning-struct-fields.md decision
// 5): a *S field (S a borrowing struct) that every literal sets to a new
// &S{...} owns that box, written *S[a]; its struct borrows what S
// borrows. Parser holds a box of Lexer, Driver a box of Parser (a
// struct promoted because of another promoted one).

import "fmt"

type Lexer struct {
	src []byte
	pos int
}

func (l *Lexer) next() byte {
	b := l.src[l.pos]
	l.pos++
	return b
}

func (l *Lexer) more() bool { return l.pos < len(l.src) }

type Parser struct {
	lx   *Lexer
	seen int
}

func NewParser(src []byte) *Parser {
	return &Parser{lx: &Lexer{src: src[1:]}}
}

func (p *Parser) step() byte {
	p.seen++
	return p.lx.next()
}

type Driver struct {
	p    *Parser
	name string
}

func (d *Driver) run() int {
	n := 0
	for d.p.lx.more() {
		n += int(d.p.step())
	}
	return n
}

func main() {
	buf := []byte{1, 2, 3, 4}
	p := NewParser(buf)
	fmt.Println(p.step(), p.step(), p.seen)
	q := &Parser{lx: &Lexer{src: buf[2:]}}
	fmt.Println(q.step(), q.lx.pos)
	d := &Driver{p: &Parser{lx: &Lexer{src: buf}}, name: "all"}
	fmt.Println(d.name, d.run(), d.p.seen)
	buf[0] = 9
	fmt.Println(buf)
}
