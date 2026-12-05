//go:build gbc

package main

// Maybe-owned fields (docs/design/0052-owning-struct-fields.md decision
// 4b): the unsafe neighbours of maybe[T, a] / mutmaybe[T, a].

type Img[a lifetime] struct {
	pix    mutmaybe[byte, a]
	stride int
}

type RO[a lifetime] struct {
	data maybe[int, a]
}

func use(v view[byte]) int { return len(v) }

// writes through a read-only maybe field (its borrowed state may be a
// shared view)
func writeThroughMaybe(xs view[int]) {
	r := RO{data: xs}
	r.data[0] = 1 // ERROR mutability "cannot assign to r.data[_]: r.data is a read-only maybe[int, a]"
}

// reassigning the field while a value read from it lives: the owned
// storage would be freed under the reader
func reassignWhileRead() {
	m := Img{pix: make([]byte, 4)}
	v := m.pix
	m.pix = make([]byte, 1) // ERROR borrow "cannot assign to m.pix because it is borrowed"
	use(v)
}

// moving the struct while a value read from the field lives
func moveWhileRead() {
	m := Img{pix: make([]byte, 4)}
	v := m.pix[1:]
	n := m // ERROR borrow "cannot move out of m because it is borrowed"
	use(v)
	_ = n
}

// re-slicing in place while a value read from the field lives
func resliceWhileRead() {
	m := Img{pix: make([]byte, 4)}
	v := m.pix
	m.pix = m.pix[1:] // ERROR borrow "cannot assign to m.pix because it is borrowed"
	use(v)
}

// the borrowed state cannot outlive its buffer
func outlivesBuffer() Img {
	buf := make([]byte, 2)
	return Img{pix: mut(buf[:])} // ERROR lifetime "cannot return a reference to local variable buf"
}

// the buffer stays borrowed while the struct lives
func bufferBorrowed() int {
	buf := make([]byte, 2)
	m := Img{pix: mut(buf[:])}
	buf[0] = 1 // ERROR borrow "cannot assign to buf[_] because it is borrowed"
	return use(m.pix)
}

// a copy of a struct with a maybe field is a move: the copy and the
// original would both free the owned state
func copyIsMove() int {
	m := Img{pix: make([]byte, 2)}
	n := m
	return use(m.pix) + use(n.pix) // ERROR move "use of moved value"
}

// no move-out of a maybe field
func moveOutField() Img {
	m := Img{pix: make([]byte, 2)}
	return Img{pix: m.pix} // ERROR move "cannot move out of m.pix: a mutmaybe[uint8, a] field cannot be moved out"
}

func takeField(m mut[Img]) {
	_ = take(m.pix) // ERROR move "cannot take m.pix: a mutmaybe[uint8, a] field cannot be moved out"
}

// a view of the field borrows the struct, not only the lifetime a: the
// owned state lives in the struct
func (m ref[Img[a]]) pixels() view[byte, a] {
	return m.pix[:] // ERROR lifetime "cannot return a value borrowing from"
}

// writes and re-slices through a shared reference
func (m ref[Img[a]]) poke() {
	m.pix[0] = 1      // ERROR mutability "cannot assign to m.pix[_], which is behind a shared reference"
	m.pix = m.pix[1:] // ERROR mutability "cannot assign to m.pix, which is behind a shared reference"
}

func main() {}
