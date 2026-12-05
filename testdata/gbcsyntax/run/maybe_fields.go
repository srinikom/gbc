//go:build gbc

package main

// Maybe-owned fields (docs/design/0052-owning-struct-fields.md decision
// 4b): a mutmaybe[T, a] field holds an owned []T or a borrowed mutview,
// a maybe[T, a] field an owned []T or a view. Reads, len, indexing,
// ranging and re-slicing work in both states; writes go through
// mutmaybe only; assignment and destruction free only owned storage.
// The leak check verifies that every owned state is freed exactly once
// (normal return, early exit, panic); the tags count destructions.

import "fmt"

type Tag struct{ name string }

func (t mut[Tag]) Drop() { fmt.Println("drop", t.name) }

type Img[a lifetime] struct {
	pix    mutmaybe[byte, a]
	stride int
	tag    Tag
}

func newImg(name string, n int) Img {
	return Img{pix: make([]byte, n), stride: 2, tag: Tag{name}}
}

func overImg[a lifetime](name string, b mutview[byte, a]) Img[a] {
	return Img[a]{pix: b, stride: 2, tag: Tag{name}}
}

func (m mut[Img[a]]) Set(i int, v byte) { m.pix[i] = v }

func (m ref[Img[a]]) Sum() int {
	s := 0
	for _, b := range m.pix {
		s += int(b)
	}
	return s
}

func (m mut[Img[a]]) Skip(n int) { m.pix = m.pix[n:] }

// Row borrows the image (the owned state lives in it), not only a.
func (m ref[Img[a]]) Row(y int) view[byte] { return m.pix[y*m.stride : (y+1)*m.stride] }

func (m mut[Img[a]]) Fill(v byte) {
	w := mut(m.pix[:])
	for i := range w {
		w[i] = v
	}
}

type Hist[a lifetime] struct {
	data maybe[int, a]
}

func (h ref[Hist[a]]) Total() int {
	t := 0
	for i := range h.data {
		t += h.data[i]
	}
	return t
}

func owned() {
	m := newImg("owned", 6)
	m.Set(0, 7)
	m.Set(5, 9)
	fmt.Println("sum", m.Sum(), "len", len(m.pix))
	fmt.Println("row 2", m.Row(2))
	m.Skip(2)
	fmt.Println("skipped", m.Sum(), len(m.pix), m.pix[3])
	r := m.Row(1)
	fmt.Println("row 1", r, len(r))
	m.pix = make([]byte, 3) // frees the old owned storage
	m.Fill(4)
	fmt.Println("refilled", m.Sum(), m.pix)
}

func borrowed() {
	buf := []byte{1, 2, 3, 4, 5, 6}
	{
		m := overImg("borrowed", mut(buf[2:]))
		m.Set(0, 30)
		fmt.Println("sum", m.Sum(), "row 0", m.Row(0))
		m.Skip(1)
		m.Fill(8)
		fmt.Println("skipped", m.Sum(), len(m.pix))
		m.pix = make([]byte, 2) // now owned: nothing of buf is freed
		m.Set(1, 1)
		fmt.Println("owned now", m.pix)
	}
	fmt.Println("buf", buf)
}

// early exit while an owned and a borrowed image are live
func early(buf mutview[byte], stop int) int {
	a := newImg("early a", 4)
	b := overImg("early b", buf)
	for i := 0; i < 4; i++ {
		a.Set(i, byte(i))
		b.Set(i, byte(10*i))
		if i == stop {
			return a.Sum() + b.Sum()
		}
	}
	return -1
}

func recovering(f func()) {
	defer func() { fmt.Println("recovered:", recover() != nil) }()
	f()
}

// a panic while an owned image is live: unwinding frees it
func panicky() {
	m := newImg("panicky", 4)
	m.Skip(1)
	m.Set(3, 1) // out of range
	fmt.Println("not reached")
}

// a re-slice past the length panics; the owned storage is freed once
func badSkip() {
	m := newImg("badSkip", 2)
	m.Skip(3)
	fmt.Println("not reached")
}

func hist() {
	xs := []int{4, 5, 6}
	h := Hist{data: xs[:]}
	fmt.Println("total", h.Total(), len(h.data))
	h.data = h.data[1:]
	fmt.Println("tail", h.Total(), h.data[0])
	h.data = []int{9, 9, 9, 9}
	h.data = h.data[2:]
	fmt.Println("owned", h.Total(), len(h.data))
	v := h.data
	fmt.Println("read", v, len(v))
}

func main() {
	fmt.Println("--- owned")
	owned()
	fmt.Println("--- borrowed")
	borrowed()
	fmt.Println("--- early")
	buf := []byte{0, 0, 0, 0}
	fmt.Println(early(mut(buf[:]), 1), buf)
	fmt.Println("--- panic")
	recovering(panicky)
	recovering(badSkip)
	fmt.Println("--- maybe")
	hist()
}

// Equivalent Go program (go run prints the same):
//
//	package main
//
//	import "fmt"
//
//	type Tag struct{ name string }
//
//	func (t *Tag) Drop() { fmt.Println("drop", t.name) }
//
//	type Img struct {
//		pix    []byte
//		stride int
//		tag    Tag
//	}
//
//	func newImg(name string, n int) *Img {
//		return &Img{pix: make([]byte, n), stride: 2, tag: Tag{name}}
//	}
//
//	func overImg(name string, b []byte) *Img {
//		return &Img{pix: b, stride: 2, tag: Tag{name}}
//	}
//
//	func (m *Img) Set(i int, v byte) { m.pix[i] = v }
//
//	func (m *Img) Sum() int {
//		s := 0
//		for _, b := range m.pix {
//			s += int(b)
//		}
//		return s
//	}
//
//	func (m *Img) Skip(n int) { m.pix = m.pix[n:] }
//
//	func (m *Img) Row(y int) []byte { return m.pix[y*m.stride : (y+1)*m.stride] }
//
//	func (m *Img) Fill(v byte) {
//		w := m.pix[:]
//		for i := range w {
//			w[i] = v
//		}
//	}
//
//	type Hist struct{ data []int }
//
//	func (h *Hist) Total() int {
//		t := 0
//		for i := range h.data {
//			t += h.data[i]
//		}
//		return t
//	}
//
//	func owned() {
//		m := newImg("owned", 6)
//		defer m.tag.Drop()
//		m.Set(0, 7)
//		m.Set(5, 9)
//		fmt.Println("sum", m.Sum(), "len", len(m.pix))
//		fmt.Println("row 2", m.Row(2))
//		m.Skip(2)
//		fmt.Println("skipped", m.Sum(), len(m.pix), m.pix[3])
//		r := m.Row(1)
//		fmt.Println("row 1", r, len(r))
//		m.pix = make([]byte, 3)
//		m.Fill(4)
//		fmt.Println("refilled", m.Sum(), m.pix)
//	}
//
//	func borrowed() {
//		buf := []byte{1, 2, 3, 4, 5, 6}
//		func() {
//			m := overImg("borrowed", buf[2:])
//			defer m.tag.Drop()
//			m.Set(0, 30)
//			fmt.Println("sum", m.Sum(), "row 0", m.Row(0))
//			m.Skip(1)
//			m.Fill(8)
//			fmt.Println("skipped", m.Sum(), len(m.pix))
//			m.pix = make([]byte, 2)
//			m.Set(1, 1)
//			fmt.Println("owned now", m.pix)
//		}()
//		fmt.Println("buf", buf)
//	}
//
//	func early(buf []byte, stop int) int {
//		a := newImg("early a", 4)
//		defer a.tag.Drop()
//		b := overImg("early b", buf)
//		defer b.tag.Drop()
//		for i := 0; i < 4; i++ {
//			a.Set(i, byte(i))
//			b.Set(i, byte(10*i))
//			if i == stop {
//				return a.Sum() + b.Sum()
//			}
//		}
//		return -1
//	}
//
//	func recovering(f func()) {
//		defer func() { fmt.Println("recovered:", recover() != nil) }()
//		f()
//	}
//
//	func panicky() {
//		m := newImg("panicky", 4)
//		defer m.tag.Drop()
//		m.Skip(1)
//		m.Set(3, 1)
//		fmt.Println("not reached")
//	}
//
//	func badSkip() {
//		m := newImg("badSkip", 2)
//		defer m.tag.Drop()
//		m.Skip(3)
//		fmt.Println("not reached")
//	}
//
//	func hist() {
//		xs := []int{4, 5, 6}
//		h := Hist{data: xs[:]}
//		fmt.Println("total", h.Total(), len(h.data))
//		h.data = h.data[1:]
//		fmt.Println("tail", h.Total(), h.data[0])
//		h.data = []int{9, 9, 9, 9}
//		h.data = h.data[2:]
//		fmt.Println("owned", h.Total(), len(h.data))
//		v := h.data
//		fmt.Println("read", v, len(v))
//	}
//
//	func main() {
//		fmt.Println("--- owned")
//		owned()
//		fmt.Println("--- borrowed")
//		borrowed()
//		fmt.Println("--- early")
//		buf := []byte{0, 0, 0, 0}
//		fmt.Println(early(buf[:], 1), buf)
//		fmt.Println("--- panic")
//		recovering(panicky)
//		recovering(badSkip)
//		fmt.Println("--- maybe")
//		hist()
//	}
