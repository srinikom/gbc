package main

// Box fields from Go (M68 T6, docs/design/0052-owning-struct-fields.md
// decision 5): a parser owning a box of a lexer keeps the lexer's buffer
// borrowed, built by a constructor or in place, as long as it is used.

type Lexer struct {
	src []byte
	pos int
}

func (l *Lexer) next() byte {
	b := l.src[l.pos]
	l.pos++
	return b
}

type Parser struct {
	lx   *Lexer
	seen int
}

func NewParser(src []byte) *Parser { return &Parser{lx: &Lexer{src: src[1:]}} }

func (p *Parser) step() byte {
	p.seen++
	return p.lx.next()
}

func bufferWritten() byte {
	buf := []byte{1, 2}
	p := NewParser(buf)
	buf[0] = 3 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return p.step()
}

func inPlace() byte {
	buf := []byte{1, 2, 3}
	p := &Parser{lx: &Lexer{src: buf[1:]}}
	v := p.step()
	buf = append(buf, 4) // ERROR borrow "cannot assign to buf because it is borrowed"
	return v + p.step()
}

func main() {
	println(bufferWritten(), inPlace())
}
