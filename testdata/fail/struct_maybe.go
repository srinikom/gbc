package main

// Maybe-owned fields from Go (M68 T5, docs/design/0052-owning-struct-fields.md
// decision 4b): the checker rejects what Go's sharing would need. A
// sub-image borrows its parent (whose pixels it may share); a slice read
// from the field keeps the struct borrowed, so the field cannot be
// reassigned under it (the owned array would be freed); a borrowed
// buffer stays borrowed while the struct lives.

type RGBA struct {
	Pix    []uint8
	Stride int
}

func NewRGBA(n int) *RGBA { return &RGBA{Pix: make([]uint8, n), Stride: 2} }

func (p *RGBA) Set(i int, v uint8) { p.Pix[i] = v }

func (p *RGBA) Sub(i int) *RGBA { return &RGBA{Pix: p.Pix[i:], Stride: p.Stride} }

func (p *RGBA) Row(y int) []uint8 { return p.Pix[y*p.Stride : (y+1)*p.Stride] }

func Over(b []uint8) *RGBA { return &RGBA{Pix: b, Stride: 2} }

// Go shares the pixels between m and s; GBC lends m to s.
func parentWhileSub() {
	m := NewRGBA(4)
	s := m.Sub(1)
	m.Set(0, 1) // ERROR borrow "cannot borrow m as mutable more than once at a time"
	s.Set(0, 2)
}

// A row read from the field, then the field reassigned: the old owned
// array would be freed under the row.
func rowThenReassign() uint8 {
	m := NewRGBA(4)
	r := m.Row(0)
	m.Pix = make([]uint8, 2) // ERROR borrow "cannot assign to m.Pix because it is borrowed"
	return r[0]
}

// The buffer a struct borrows cannot be written around it.
func bufferBorrowed() uint8 {
	b := []uint8{1, 2}
	m := Over(b)
	b[0] = 3 // ERROR borrow "cannot assign to b[_] because it is borrowed"
	m.Set(1, 4)
	return b[1]
}

func main() {
	parentWhileSub()
	println(rowThenReassign(), bufferBorrowed())
}
