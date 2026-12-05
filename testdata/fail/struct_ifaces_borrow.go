package main

// Interface values of borrowing structs from Go (M68 T7,
// docs/design/0052-owning-struct-fields.md decision 6): Over returns a
// Source[_] that borrows its argument, which stays borrowed while the
// value lives and to the end of its scope (destroying an interface
// value may use what it borrows: its dynamic type may have a Drop).

import "fmt"

type Source interface {
	Next() byte
	Len() int
}

type reader struct {
	buf []byte
	pos int
}

func (r *reader) Next() byte {
	c := r.buf[r.pos]
	r.pos++
	return c
}

func (r *reader) Len() int { return len(r.buf) - r.pos }

func Over(src []byte) Source {
	return &reader{buf: src[1:]}
}

func written() byte {
	buf := []byte{1, 2, 3}
	r := Over(buf)
	buf[1] = 7 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return r.Next()
}

func writtenAfterLastUse() byte {
	buf := []byte{1, 2, 3}
	r := Over(buf)
	v := r.Next()
	buf[1] = 7 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return v
}

func main() {
	fmt.Println(written(), writtenAfterLastUse())
}
