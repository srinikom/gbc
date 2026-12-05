package main

// Maybe-owned fields (M68 T5, docs/design/0052-owning-struct-fields.md
// decision 4b): a slice field stored owned data at one construction and
// borrowed data at another, where the owned store cannot be hoisted into
// a local (the struct is returned), becomes mutmaybe (written through)
// or maybe (read only). RGBA is image's shape: NewRGBA owns its pixels,
// Sub borrows its receiver's, and both are written through; reader is
// filled from a dead owned local in one constructor and borrows a
// caller's buffer in the other, and re-slices its field as it reads.

import "fmt"

type RGBA struct {
	Pix    []uint8
	Stride int
	W, H   int
}

func NewRGBA(w, h int) *RGBA {
	return &RGBA{Pix: make([]uint8, w*h), Stride: w, W: w, H: h}
}

func (p *RGBA) Set(x, y int, v uint8) { p.Pix[y*p.Stride+x] = v }

func (p *RGBA) At(x, y int) uint8 { return p.Pix[y*p.Stride+x] }

func (p *RGBA) Sub(x, y, w, h int) *RGBA {
	i := y*p.Stride + x
	return &RGBA{Pix: p.Pix[i:], Stride: p.Stride, W: w, H: h}
}

func (p *RGBA) Sum() int {
	s := 0
	for y := 0; y < p.H; y++ {
		for x := 0; x < p.W; x++ {
			s += int(p.At(x, y))
		}
	}
	return s
}

func (p *RGBA) Row(y int) []uint8 { return p.Pix[y*p.Stride : y*p.Stride+p.W] }

type reader struct {
	buf []byte
	n   int
}

func newReader(n int) *reader {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(10 + i)
	}
	return &reader{buf: b}
}

func readerOver(src []byte) *reader { return &reader{buf: src[1:]} }

func (r *reader) next() byte {
	c := r.buf[0]
	r.buf = r.buf[1:]
	r.n++
	return c
}

func (r *reader) rest() int { return len(r.buf) }

func main() {
	m := NewRGBA(4, 3)
	m.Set(1, 1, 5)
	m.Set(3, 2, 1)
	s := m.Sub(1, 1, 2, 2)
	s.Set(1, 0, 7)
	s.Set(1, 1, 2)
	fmt.Println(s.At(0, 0), s.Sum(), s.Row(1))
	fmt.Println(m.Sum(), m.At(2, 1), m.Row(2))

	r := newReader(4)
	fmt.Println(r.next(), r.next(), r.rest(), r.n)
	in := []byte{7, 8, 9}
	o := readerOver(in)
	fmt.Println(o.next(), o.rest())
	fmt.Println(in)
}
