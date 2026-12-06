package main

// Empty non-nil slices of owned elements (docs/design/0054-empty-slices.md):
// the empty sentinel is destroyed (never freed), grown into fresh
// storage, replaced, moved and destroyed while unwinding; the leak check
// counts every allocation and free, so a sentinel that were freed or
// allocated would show. A maybe field (0052 decision 4b) made from an
// empty literal is re-sliced and destroyed. The golden equals the Go
// program at the end, which prints Drop's lines where GBC destroys.

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func mk(name string) *Res { return &Res{name: name} }

type bag struct {
	items []*Res
	names []string
}

func newBag() bag { return bag{items: []*Res{}, names: make([]string, 0)} }

// reader's buf is owned in newReader and borrowed in readerOver: a
// maybe field
type reader struct {
	buf []byte
	n   int
}

func newReader() *reader {
	b := []byte{}
	return &reader{buf: b}
}

func readerOver(src []byte) *reader { return &reader{buf: src[1:]} }

func (r *reader) skip() {
	r.buf = r.buf[0:]
	r.n++
}

func (r *reader) rest() int { return len(r.buf) }

func fill(n int) []*Res {
	rs := []*Res{}
	for i := 0; i < n; i++ {
		rs = append(rs, mk(fmt.Sprint("r", i)))
	}
	return rs
}

func unwind() {
	defer func() { fmt.Println("recovered:", recover()) }()
	rs := []*Res{}
	names := []string{}
	fmt.Println("live", rs == nil, names == nil)
	var none []*Res
	fmt.Println(none[0].name)
}

func main() {
	b := newBag()
	fmt.Println("bag", b.items == nil, b.names == nil, len(b.items), len(b.names))
	b.items = append(b.items, mk("a"))
	b.names = append(b.names, fmt.Sprint("n", 1))
	fmt.Println("bag", len(b.items), b.names)

	// replaced: the empty slice is destroyed, the new one owned
	rs := []*Res{}
	rs = fill(2)
	fmt.Println("filled", len(rs))
	rs = []*Res{}
	fmt.Println("emptied", rs == nil)

	// moved
	e := []string{}
	moved := e
	fmt.Println("moved", moved == nil, len(moved))
	words := []string{}
	for i := 0; i < 3; i++ {
		words = append(words, fmt.Sprint("w", i))
	}
	fmt.Println(words)

	// nested empty slices of owned elements
	grid := [][]string{{}, {}, nil}
	grid[1] = append(grid[1], fmt.Sprint("x", 1))
	fmt.Println(grid, grid[0] == nil, grid[2] == nil)

	// a maybe field from an empty literal, re-sliced
	r := newReader()
	r.skip()
	fmt.Println("reader", r.rest(), r.n)
	in := []byte{7, 8, 9}
	o := readerOver(in)
	o.skip()
	fmt.Println("over", o.rest(), o.n)

	unwind()
	fmt.Println("end")
}

// Equivalent Go program (same output):
//
//	package main
//
//	// Empty non-nil slices of owned elements (docs/design/0054-empty-slices.md):
//	// the empty sentinel is destroyed (never freed), grown into fresh
//	// storage, replaced, moved and destroyed while unwinding; the leak check
//	// counts every allocation and free, so a sentinel that were freed or
//	// allocated would show. A maybe field (0052 decision 4b) made from an
//	// empty literal is re-sliced and destroyed. The golden equals the Go
//	// program at the end, which prints Drop's lines where GBC destroys.
//
//	import "fmt"
//
//	type Res struct{ name string }
//
//	func drop(rs ...*Res) {
//		for _, r := range rs {
//			fmt.Println("drop", r.name)
//		}
//	}
//
//	func mk(name string) *Res { return &Res{name: name} }
//
//	type bag struct {
//		items []*Res
//		names []string
//	}
//
//	func newBag() bag { return bag{items: []*Res{}, names: make([]string, 0)} }
//
//	// reader's buf is owned in newReader and borrowed in readerOver: a
//	// maybe field
//	type reader struct {
//		buf []byte
//		n   int
//	}
//
//	func newReader() *reader {
//		b := []byte{}
//		return &reader{buf: b}
//	}
//
//	func readerOver(src []byte) *reader { return &reader{buf: src[1:]} }
//
//	func (r *reader) skip() {
//		r.buf = r.buf[0:]
//		r.n++
//	}
//
//	func (r *reader) rest() int { return len(r.buf) }
//
//	func fill(n int) []*Res {
//		rs := []*Res{}
//		for i := 0; i < n; i++ {
//			rs = append(rs, mk(fmt.Sprint("r", i)))
//		}
//		return rs
//	}
//
//	func unwind() {
//		defer func() { fmt.Println("recovered:", recover()) }()
//		rs := []*Res{}
//		names := []string{}
//		fmt.Println("live", rs == nil, names == nil)
//		var none []*Res
//		fmt.Println(none[0].name)
//	}
//
//	func main() {
//		b := newBag()
//		fmt.Println("bag", b.items == nil, b.names == nil, len(b.items), len(b.names))
//		b.items = append(b.items, mk("a"))
//		b.names = append(b.names, fmt.Sprint("n", 1))
//		fmt.Println("bag", len(b.items), b.names)
//
//		// replaced: the empty slice is destroyed, the new one owned
//		rs := []*Res{}
//		rs = fill(2)
//		fmt.Println("filled", len(rs))
//		drop(rs...)
//		rs = []*Res{}
//		fmt.Println("emptied", rs == nil)
//
//		// moved
//		e := []string{}
//		moved := e
//		fmt.Println("moved", moved == nil, len(moved))
//		words := []string{}
//		for i := 0; i < 3; i++ {
//			words = append(words, fmt.Sprint("w", i))
//		}
//		fmt.Println(words)
//
//		// nested empty slices of owned elements
//		grid := [][]string{{}, {}, nil}
//		grid[1] = append(grid[1], fmt.Sprint("x", 1))
//		fmt.Println(grid, grid[0] == nil, grid[2] == nil)
//
//		// a maybe field from an empty literal, re-sliced
//		r := newReader()
//		r.skip()
//		fmt.Println("reader", r.rest(), r.n)
//		in := []byte{7, 8, 9}
//		o := readerOver(in)
//		o.skip()
//		fmt.Println("over", o.rest(), o.n)
//
//		unwind()
//		fmt.Println("end")
//		drop(b.items...)
//	}
