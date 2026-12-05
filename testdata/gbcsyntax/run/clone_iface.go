//go:build gbc

package main

// Cloneable interfaces (docs/design/0039-cloneable-interfaces.md): an
// interface that embeds cloneable accepts only cloneable dynamic types,
// and clone(i) boxes a clone of the dynamic value (deep for owned data,
// another handle for channels and arc). The shared Res is destroyed once,
// when its last handle goes, on a normal return, an early return and a
// panic. nil clones to nil; clone(ref[I]) gives an owned I; assertions
// and type switches from any test cloneability at run time.

import (
	"fmt"
	"os"
)

type Shape interface {
	cloneable
	Area() float64
	Name() string
}

type Sq struct{ s float64 }

func (q ref[Sq]) Area() float64 { return q.s * q.s }
func (q ref[Sq]) Name() string  { return "sq" }

type Poly struct {
	name string
	pts  []float64
}

func (p ref[Poly]) Area() float64 {
	t := 0.0
	for _, x := range p.pts {
		t += x
	}
	return t
}
func (p ref[Poly]) Name() string { return clone(p.name) }

// Res has a destructor: not cloneable itself, but arc[Res] is.
type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Shared struct{ r arc[Res] }

func (s ref[Shared]) Area() float64 { return 0 }
func (s ref[Shared]) Name() string  { return clone(s.r.name) }

// Pipe holds a channel handle; its clone sends on the same channel.
type Pipe struct{ ch chan int }

func (p ref[Pipe]) Area() float64 { return float64(len(p.ch)) }
func (p ref[Pipe]) Name() string  { return "pipe" }

// File is not cloneable (*os.File has a destructor): it implements Plain,
// but never Shape.
type File struct{ f *os.File }

func (q ref[File]) Area() float64 { return -1 }
func (q ref[File]) Name() string  { return "file" }

type Plain interface {
	Area() float64
	Name() string
}

type Holder struct {
	label string
	s     Shape
}

func early(s Shape, stop bool) string {
	c := clone(s)
	if stop {
		return "early " + c.Name()
	}
	return "late " + c.Name()
}

func panics(s Shape) {
	c := clone(s)
	panic("boom with " + c.Name())
}

func main() {
	var a Shape = &Sq{2}
	b := clone(a)
	fmt.Println(a.Area(), b.Area(), a.Name())

	var p Shape = &Poly{"tri", []float64{1, 2, 3}}
	q := clone(p)
	fmt.Println(p.Area(), q.Area(), q.Name())

	var n Shape
	m := clone(n)
	fmt.Println("nil clone is nil:", m == nil)

	r := &p
	c := clone(r)
	fmt.Println("clone of ref:", c.Name())

	h := Holder{"h", &Sq{3}}
	h2 := clone(h)
	fmt.Println(h2.label, h2.s.Area())

	shapes := []Shape{&Sq{1}, &Poly{"p", []float64{5}}}
	more := clone(shapes)
	fmt.Println(len(more), more[1].Area())

	ch := make(chan int, 4)
	var pp Shape = &Pipe{clone(ch)}
	pc := clone(pp)
	ch <- 1
	ch <- 2
	fmt.Println("same channel:", pp.Area(), pc.Area())

	{
		var s Shape = &Shared{arc(Res{"one"})}
		s2 := clone(s)
		fmt.Println(early(s2, true))
		fmt.Println(early(s, false))
		fmt.Println("end of block")
	}
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		var s Shape = &Shared{arc(Res{"two"})}
		panics(s)
	}()

	var x any = &Sq{1}
	s, ok := x.(Shape)
	fmt.Println("any to Shape:", ok, s.Area())
	switch v := x.(type) {
	case Shape:
		fmt.Println("switch: shape", v.Name())
	default:
		fmt.Println("switch: other")
	}
	var y any = &File{nil}
	_, ok = y.(Shape)
	fmt.Println("File as Shape:", ok)
	var pl Plain = &File{nil}
	switch pl.(type) {
	case Shape:
		fmt.Println("switch: shape")
	default:
		fmt.Println("switch: not a shape")
	}
	_, ok = pl.(Plain)
	fmt.Println("File as Plain:", ok)
}

// Equivalent Go program (same output; Go has no clone or destructors: the
// copies share the values, and "drop" is printed where GBC destroys Res):
//
//	package main
//
//	import (
//		"fmt"
//		"os"
//	)
//
//	type Shape interface {
//		Area() float64
//		Name() string
//	}
//
//	type Sq struct{ s float64 }
//
//	func (q *Sq) Area() float64 { return q.s * q.s }
//	func (q *Sq) Name() string  { return "sq" }
//
//	type Poly struct {
//		name string
//		pts  []float64
//	}
//
//	func (p *Poly) Area() float64 {
//		t := 0.0
//		for _, x := range p.pts {
//			t += x
//		}
//		return t
//	}
//	func (p *Poly) Name() string { return p.name }
//
//	type Res struct{ name string }
//
//	type Shared struct{ r *Res }
//
//	func (s *Shared) Area() float64 { return 0 }
//	func (s *Shared) Name() string  { return s.r.name }
//
//	type Pipe struct{ ch chan int }
//
//	func (p *Pipe) Area() float64 { return float64(len(p.ch)) }
//	func (p *Pipe) Name() string  { return "pipe" }
//
//	type File struct{ f *os.File }
//
//	func (q *File) Area() float64 { return -1 }
//	func (q *File) Name() string  { return "file" }
//
//	type Plain interface {
//		Area() float64
//		Name() string
//	}
//
//	type Holder struct {
//		label string
//		s     Shape
//	}
//
//	func early(s Shape, stop bool) string {
//		c := s
//		if stop {
//			return "early " + c.Name()
//		}
//		return "late " + c.Name()
//	}
//
//	func panics(s Shape) {
//		c := s
//		panic("boom with " + c.Name())
//	}
//
//	func main() {
//		var a Shape = &Sq{2}
//		b := a
//		fmt.Println(a.Area(), b.Area(), a.Name())
//
//		var p Shape = &Poly{"tri", []float64{1, 2, 3}}
//		q := p
//		fmt.Println(p.Area(), q.Area(), q.Name())
//
//		var n Shape
//		m := n
//		fmt.Println("nil clone is nil:", m == nil)
//
//		r := &p
//		c := *r
//		fmt.Println("clone of ref:", c.Name())
//
//		h := Holder{"h", &Sq{3}}
//		h2 := h
//		fmt.Println(h2.label, h2.s.Area())
//
//		shapes := []Shape{&Sq{1}, &Poly{"p", []float64{5}}}
//		more := shapes
//		fmt.Println(len(more), more[1].Area())
//
//		ch := make(chan int, 4)
//		var pp Shape = &Pipe{ch}
//		pc := pp
//		ch <- 1
//		ch <- 2
//		fmt.Println("same channel:", pp.Area(), pc.Area())
//
//		{
//			var s Shape = &Shared{&Res{"one"}}
//			s2 := s
//			fmt.Println(early(s2, true))
//			l := early(s, false)
//			fmt.Println("drop one")
//			fmt.Println(l)
//			fmt.Println("end of block")
//		}
//		func() {
//			defer func() { fmt.Println("recovered:", recover()) }()
//			defer fmt.Println("drop two")
//			var s Shape = &Shared{&Res{"two"}}
//			panics(s)
//		}()
//
//		var x any = &Sq{1}
//		s, ok := x.(Shape)
//		fmt.Println("any to Shape:", ok, s.Area())
//		switch v := x.(type) {
//		case Shape:
//			fmt.Println("switch: shape", v.Name())
//		default:
//			fmt.Println("switch: other")
//		}
//		var y any = &File{nil}
//		_, ok = y.(interface {
//			Shape
//			cloneable()
//		})
//		fmt.Println("File as Shape:", ok)
//		var pl Plain = &File{nil}
//		switch pl.(type) {
//		case interface {
//			Shape
//			cloneable()
//		}:
//			fmt.Println("switch: shape")
//		default:
//			fmt.Println("switch: not a shape")
//		}
//		_, ok = pl.(Plain)
//		fmt.Println("File as Plain:", ok)
//	}
