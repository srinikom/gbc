// gocompat
package main

import "fmt"

// Struct embedding (docs/design/0021-embedding.md): promoted fields and
// methods, shadowing by depth, embedded interfaces, interface satisfaction
// through promoted methods, and printing.

type Point struct {
	X, Y int
}

func (p Point) Sum() int        { return p.X + p.Y }
func (p Point) String() string  { return fmt.Sprintf("(%d,%d)", p.X, p.Y) }
func (p Point) Scale(k int) int { return k * p.Sum() }

type Size struct {
	W, H int
}

func (s Size) Area() int { return s.W * s.H }

type Rect struct {
	Point
	Size
	ID int
}

// Rect's own Sum shadows Point.Sum; Point's is still reachable explicitly.
func (r Rect) Sum() int { return r.Point.Sum() + r.W + r.H }

type Deep struct {
	Rect
	X int // shadows Rect.Point.X
}

type Areaer interface {
	Area() int
}

type Summer interface {
	Sum() int
	Scale(k int) int
}

type Labeled struct {
	Areaer
	Label string
}

type Speaker interface{ Speak() string }

type Dog struct{ id int }

func (d Dog) Speak() string { return fmt.Sprintf("dog %d: woof", d.id) }

type Loud struct {
	Speaker
	times int
}

func total(xs []Areaer) int {
	n := 0
	for i := range xs {
		n += xs[i].Area()
	}
	return n
}

func main() {
	r := Rect{Point{1, 2}, Size{3, 4}, 7}
	fmt.Println(r.X, r.Y, r.W, r.H, r.ID)
	fmt.Println(r.Sum(), r.Point.Sum(), r.Area(), r.Scale(10))
	r.X = 10
	r.Size.W = 5
	fmt.Println(r.Point, r.Area())

	d := Deep{Rect: r, X: 99}
	fmt.Println(d.X, d.Rect.X, d.Point.X, d.Y, d.Area(), d.Sum())

	var a Areaer = &Rect{Point{0, 0}, Size{2, 5}, 1}
	var s Summer = &Rect{Point{1, 1}, Size{1, 1}, 2}
	fmt.Println(a.Area(), s.Sum(), s.Scale(2))

	l := Labeled{Areaer: &Size{6, 7}, Label: "six-by-seven"}
	fmt.Println(l.Label, l.Area())
	var a2 Areaer = &Labeled{&Rect{Point{}, Size{2, 2}, 0}, "x"}
	fmt.Println(a2.Area())

	fmt.Println(total([]Areaer{&Size{1, 2}, &Rect{Size: Size{3, 3}}, &Labeled{Areaer: &Size{2, 2}}}))

	var sp Speaker = &Loud{&Dog{3}, 2}
	fmt.Println(sp.Speak())

	fmt.Printf("%v %+v\n", Size{1, 2}, Rect{Point{1, 2}, Size{3, 4}, 9})
	fmt.Println(Rect{ID: 1}.Sum())

	scale := r.Scale // a method value of a promoted method
	area := d.Area
	fmt.Println(scale(3), area())
}
