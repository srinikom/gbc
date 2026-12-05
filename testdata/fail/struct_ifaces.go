package main

// Interface values of borrowing structs from Go (M68 T7,
// docs/design/0052-owning-struct-fields.md decision 6): Over returns a
// Source[_] that borrows its argument. It never becomes a lifetime-free
// interface value: not in a variable, a slice, a channel or a result of
// interface type (globals are read-only in GBC). The borrow checker's
// side is in struct_ifaces_borrow.go.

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

func asPlain(buf []byte) int {
	var s Source
	s = Over(buf) // ERROR lifetime "cannot convert Over(...) (type Source[_]) to Source in assignment: its value borrows"
	return s.Len()
}

func inSlice(buf []byte) int {
	xs := []Source{Over(buf)} // ERROR lifetime "cannot convert Over(...) (type Source[_]) to Source in slice literal: its value borrows"
	return len(xs)
}

func sent(buf []byte, ch chan Source) {
	ch <- Over(buf) // ERROR lifetime "cannot convert Over(...) (type Source[_]) to Source in send: its value borrows"
}

func returned(buf []byte) Source {
	r := Over(buf)
	return r // ERROR lifetime "cannot convert r (type Source[_]) to Source in return statement: its value borrows"
}

func main() {
	ch := make(chan Source, 1)
	sent([]byte{1, 2}, ch)
	fmt.Println(asPlain([]byte{1, 2}), inSlice([]byte{1, 2}), returned([]byte{1, 2}).Len())
}
