package main

// Box fields (M68 T6, docs/design/0052-owning-struct-fields.md decision
// 5): what keeps a rejection. A *S field is a box field only when every
// literal sets it to a new &S{...} and nothing assigns it; a box of a
// borrowing struct anywhere else is rejected. Each case has its own lexer
// type. The checker's side (a buffer written while a box field holds it)
// is in fail/struct_boxes.go.

import "fmt"

type Lexer struct{ src []byte }

// assigned after construction
type Reset struct{ lx *Lexer }

func (r *Reset) reset(b []byte) {
	r.lx = &Lexer{src: b[1:]} // CANNOT "Lexer borrows and cannot be stored in a box (&Lexer{...})"
}

// a literal not setting the field
type LazyLexer struct{ src []byte }

type Lazy struct {
	lx *LazyLexer
	n  int
}

func lazy(b []byte) *Lazy {
	if len(b) == 0 {
		return &Lazy{n: 1}
	}
	return &Lazy{lx: &LazyLexer{src: b[1:]}} // CANNOT "Lazy.lx is a box field only when every Lazy literal sets it"
}

// a box kept in a slice
func many(b []byte) int {
	xs := []*Lexer{&Lexer{src: b[1:]}} // CANNOT "Lexer borrows and cannot"
	return len(xs)
}

func main() {
	r := &Reset{lx: &Lexer{src: []byte{1, 2}}}
	r.reset([]byte{3, 4})
	fmt.Println(len(r.lx.src), lazy([]byte{1, 2}).n, many([]byte{1, 2}))
}
