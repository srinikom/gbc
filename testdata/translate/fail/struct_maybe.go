package main

// Maybe-owned fields (M68 T5, docs/design/0052-owning-struct-fields.md
// decision 4b): what keeps a rejection. A struct with a maybe field is
// not copied (Go's copies share the array; a GBC copy of an owned state
// would free it twice); a field appended to, of elements GBC destroys,
// or declared with another field keeps "both owns and borrows". Each
// case uses its own struct type.

import "fmt"

// A copy of a struct whose field became a maybe field.
type Img struct{ pix []byte }

func newImg(n int) *Img { return &Img{pix: make([]byte, n)} }

func (m *Img) sub(i int) *Img { return &Img{pix: m.pix[i:]} }

func copyImg(m *Img) int {
	c := *m // CANNOT "Img may own the array of its field pix (owned at some stores, borrowed at others) and cannot be copied"
	return len(c.pix)
}

// Appended to: a maybe field has no append.
type Grow struct{ buf []byte }

func newGrow() *Grow { return &Grow{buf: make([]byte, 0, 4)} }

func (g *Grow) add(b byte) { g.buf = append(g.buf, b) }

func growOver(b []byte) *Grow {
	return &Grow{buf: b[1:]} // CANNOT "Grow.buf both owns and borrows its slice"
}

// Elements GBC destroys (strings): no maybe field.
type Words struct{ w []string }

func newWords() *Words { return &Words{w: make([]string, 2)} }

func wordsOver(ws []string) *Words {
	return &Words{w: ws[1:]} // CANNOT "Words.w both owns and borrows its slice"
}

// Declared together with another field.
type Two struct{ a, b []byte }

func newTwo() *Two { return &Two{a: make([]byte, 1), b: make([]byte, 1)} }

func twoOver(x []byte) *Two {
	return &Two{
		a: x[1:], // CANNOT "Two.a both owns and borrows its slice"
		b: x[1:], // CANNOT "Two.b both owns and borrows its slice"
	}
}

func main() {
	m := newImg(4)
	fmt.Println(len(m.sub(1).pix), copyImg(m))
	g := newGrow()
	g.add(1)
	fmt.Println(len(growOver([]byte{1, 2}).buf), len(g.buf))
	fmt.Println(len(newWords().w), len(wordsOver([]string{"a", "b"}).w))
	fmt.Println(len(newTwo().a), len(twoOver([]byte{1, 2}).b))
}
