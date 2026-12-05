//go:build gbc

package main

// Interfaces (docs/design/0005-interfaces.md): owned interface values built
// from boxes, borrowed interfaces (ref[I]/mut[I]) of plain values, mutating
// methods, embedding, interface-to-interface conversion, assertions, type
// switches, Drop through interfaces, and printing. Built with the leak check.

import "fmt"

type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

type Named interface {
	Shape
	Name() string
}

type Circle struct{ R float64 }

func (c ref[Circle]) Area() float64   { return 3 * c.R * c.R }
func (c mut[Circle]) Scale(f float64) { c.R *= f }
func (c ref[Circle]) Name() string    { return "circle" }

type Rect struct{ W, H float64 }

func (r ref[Rect]) Area() float64   { return r.W * r.H }
func (r mut[Rect]) Scale(f float64) { r.W *= f; r.H *= f }
func (r ref[Rect]) String() string  { return fmt.Sprintf("Rect(%gx%g)", r.W, r.H) }

// Copy types may implement methods by value.
type Sq struct{ S float64 }

func (s Sq) Area() float64   { return s.S * s.S }
func (s Sq) Scale(f float64) {} // by-value receiver: scales a copy
func (s Sq) String() string  { return fmt.Sprintf("Sq<%g>", s.S) }

type Res struct{ Name string }

func (r mut[Res]) Drop()           { fmt.Println("drop", r.Name) }
func (r ref[Res]) Area() float64   { return 0 }
func (r mut[Res]) Scale(f float64) {}

type Counter interface {
	Inc(mut)
	Get() int
}

type C struct{ N int }

func (c mut[C]) Inc()     { c.N++ }
func (c ref[C]) Get() int { return c.N }

type Holder struct {
	S   Shape
	Tag string
}

func total(shapes view[Shape]) float64 {
	t := 0.0
	for i := range shapes {
		t += shapes[i].Area()
	}
	return t
}

func grow(s mut[Shape]) { s.Scale(2) }

func bump(c mut[Counter]) {
	c.Inc()
	c.Inc()
}

func make2(big bool) Shape {
	if big {
		return &Sq{10}
	}
	return &Res{"made"}
}

func biggest(shapes view[Shape]) ref[Shape] {
	best := &shapes[0]
	for i := range shapes {
		if shapes[i].Area() > best.Area() {
			best = &shapes[i]
		}
	}
	return best
}

func describe(s ref[Shape]) string {
	switch v := s.(type) {
	case Circle:
		return fmt.Sprintf("circle r=%g", v.R)
	case *Rect: // x.(*T) is the same as x.(T)
		return fmt.Sprintf("rect %gx%g", v.W, v.H)
	case Sq, Res:
		return fmt.Sprintf("sq or res, area %g", v.Area())
	default:
		return "other"
	}
}

func kind(x ref[any]) string {
	switch v := x.(type) {
	case nil:
		return "nil"
	case int:
		return fmt.Sprintf("int %d", *v)
	case string, float64:
		return fmt.Sprint("string or float ", v)
	case Named:
		return "named " + v.Name()
	case Shape:
		return fmt.Sprint("shape ", v.Area())
	}
	return "unknown"
}

func modify(x mut[any]) {
	switch v := x.(type) {
	case C:
		v.N = 100
	case Counter:
		v.Inc()
	}
}

func main() {
	// owned interfaces in a slice; mutating through mut[Shape]
	shapes := []Shape{&Circle{1}, &Rect{2, 3}, &Sq{2}}
	grow(mut(shapes[0]))
	shapes[1].Scale(0.5)
	fmt.Println(total(shapes[:]), shapes)
	fmt.Println(biggest(shapes[:]).Area())

	// borrowed interfaces of plain values: no allocation
	c := Circle{3}
	var r ref[Shape] = &c
	fmt.Println(r.Area(), describe(r), describe(&shapes[1]), describe(&shapes[2]))
	m := Rect{1, 1}
	var ms mut[Shape] = mut(m)
	ms.Scale(3)
	fmt.Println(m, describe(&m))

	// comma-ok assertions borrow the dynamic value
	if k, ok := shapes[0].(Circle); ok {
		fmt.Println("circle", k.R)
	}
	if _, ok := shapes[1].(Circle); !ok {
		fmt.Println("not a circle")
	}
	fmt.Println(shapes[0].(Circle).R, shapes[2].(Sq).S)

	// nil interfaces; reassignment destroys the old dynamic value
	var none Shape
	fmt.Println(none == nil, none)
	h := Holder{S: make2(true), Tag: "h"}
	fmt.Println(h.S.Area(), h)
	h.S = make2(false)
	fmt.Println(h.S.Area(), h.S != nil)
	h.S = &Circle{1} // drops Res "made"
	fmt.Println("replaced")

	// embedding and interface-to-interface conversion
	var n Named = &Circle{2}
	var s Shape = n // moves the box
	fmt.Println(s.Area(), kind(&s))
	if v, ok := s.(Named); ok {
		fmt.Println("still named:", v.Name())
	}
	var cnt Counter = &C{}
	cnt.Inc()
	bump(mut(cnt))
	fmt.Println(cnt.Get())

	// any
	x := 5
	str := "hi"
	f := 2.5
	var nothing any
	sq := Sq{4}
	fmt.Println(kind(&x), kind(&str), kind(&f), kind(&nothing), kind(&sq), kind(&m))
	cc := C{1}
	modify(mut(cc))
	var ac any = &C{7}
	modify(mut(ac))
	fmt.Println(cc.N, ac)

	// closures capturing interface variables (by reference or by move)
	var cs Shape = &Res{"captured"}
	replace := func() { cs = &Circle{1} } // drops Res "captured"
	replace()
	areaOf := &func() float64 { return cs.Area() } // cs moves into the closure
	fmt.Println(areaOf())

	// Drop runs when the owning interface is destroyed
	{
		var d Shape = &Res{"scoped"}
		fmt.Println("area", d.Area())
	}
	shapes = append(shapes, &Res{"in slice"})
	fmt.Println(len(shapes), "end")
	valueBoxes()
}

// valueBoxes: a value converted to an interface is boxed implicitly; the
// interface records a Res, not a *Res (0043 decision 2), and destroys it
// once, also after a conversion to another interface.
func valueBoxes() {
	{
		var v Shape = Res{"value"}
		fmt.Printf("%v %+v %T\n", v, v, v)
		var a any = v // moves v
		fmt.Printf("%v %T\n", a, a)
		var p Shape = &Res{"box"}
		fmt.Printf("%v %T\n", p, p)
	}
	vs := []any{Res{"elem"}, [2]int{1, 2}, map[string]int{"k": 1}}
	fmt.Println(vs...)
	fmt.Println("values end")
}
