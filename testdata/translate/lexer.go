package main

// Borrowing structs (M23, docs/design/0025-translator-lifetimes.md
// decisions 1 and 2): a lexer over a []byte it does not own, with a peek
// method and sub-slice results, and a cursor that writes through its
// slice field and hands out element pointers the caller writes through.

import "fmt"

type Lexer struct {
	src []byte
	pos int
}

func (l *Lexer) peek() byte {
	if l.pos < len(l.src) {
		return l.src[l.pos]
	}
	return 0
}

func (l *Lexer) skipSpace() {
	for l.peek() == ' ' {
		l.pos++
	}
}

func (l *Lexer) word() []byte {
	l.skipSpace()
	start := l.pos
	for l.pos < len(l.src) && l.src[l.pos] != ' ' {
		l.pos++
	}
	return l.src[start:l.pos]
}

func (l *Lexer) rest() []byte { return l.src[l.pos:] }

func (l *Lexer) reset(src []byte) {
	l.src = src
	l.pos = 0
}

type Cursor struct {
	data []int
	i    int
}

func (c *Cursor) set(v int) { c.data[c.i] = v }

func (c *Cursor) at(i int) *int { return &c.data[i] }

func (c *Cursor) next() bool {
	c.i++
	return c.i < len(c.data)
}

func main() {
	text := []byte("let x = 42  in  x")
	lx := Lexer{src: text}
	var words []string
	for {
		w := lx.word()
		if len(w) == 0 {
			break
		}
		words = append(words, string(w))
	}
	fmt.Println(len(words), words)

	lx2 := Lexer{src: text[4:]}
	first := lx2.word()
	fmt.Printf("%s|%s|%c\n", first, lx2.rest(), lx2.peek())
	other := []byte("a b")
	lx2.reset(other)
	fmt.Println(string(lx2.word()), string(lx2.word()), lx2.peek())

	nums := []int{1, 2, 3, 4}
	c := Cursor{data: nums}
	c.set(10)
	for c.next() {
		c.set(c.i * 100)
	}
	*c.at(0) += 5
	p := c.at(1)
	*p *= 2
	fmt.Println(nums)
}
