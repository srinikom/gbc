package main

// Interface values of borrowing structs (M68 T7,
// docs/design/0052-owning-struct-fields.md decision 6): a function
// whose interface result is a box of a borrowing struct returns I[_],
// an owned interface value that borrows like the struct (here: the
// receiver, or the slice argument). SubImage is image's shape: the
// sub-image shares its parent's pixels (a maybe field), returned as an
// Image; the reader borrows its caller's buffer, returned as a Source.

import "fmt"

type Image interface {
	At(x, y int) uint8
	Bounds() (int, int)
}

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

func (p *RGBA) Bounds() (int, int) { return p.W, p.H }

// SubImage returns an image sharing p's pixels.
func (p *RGBA) SubImage(x, y, w, h int) Image {
	if w <= 0 || h <= 0 {
		return &RGBA{}
	}
	i := y*p.Stride + x
	return &RGBA{Pix: p.Pix[i:], Stride: p.Stride, W: w, H: h}
}

func sum(m Image) int {
	w, h := m.Bounds()
	s := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s += int(m.At(x, y))
		}
	}
	return s
}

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

// Over returns a Source reading src from its second byte.
func Over(src []byte) Source {
	return &reader{buf: src[1:]}
}

// show prints a sub-image; it is destroyed when show returns, which
// ends the borrow of m (an interface value's destruction may use what it
// borrows, so it keeps the borrow to the end of its scope).
func show(m *RGBA, x, y, w, h int) {
	s := m.SubImage(x, y, w, h)
	sw, sh := s.Bounds()
	if sw > 0 {
		fmt.Println(sw, sh, s.At(0, 0), s.At(1, 0), s.At(1, 1))
	}
	fmt.Println(sum(s))
}

func main() {
	m := NewRGBA(4, 3)
	m.Set(1, 1, 5)
	m.Set(2, 1, 6)
	m.Set(3, 2, 1)
	show(m, 1, 1, 2, 2)
	show(m, 0, 0, 0, 0)
	fmt.Println(m.At(2, 1))

	buf := []byte{9, 1, 2, 3}
	r := Over(buf)
	n := 0
	for r.Len() > 0 {
		n += int(r.Next())
	}
	fmt.Println(n)
	var local Source = &reader{buf: buf[2:]}
	fmt.Println(local.Next(), local.Len())
}
