package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type Shape interface {
	Area() float64
	Perimeter() float64
	Name() string
}

type Circle struct{ R float64 }
type Rect struct{ W, H float64 }
type Polygon struct {
	label  string
	points [][2]float64
}

func (c Circle) Area() float64      { return math.Pi * c.R * c.R }
func (c Circle) Perimeter() float64 { return 2 * math.Pi * c.R }
func (c Circle) Name() string       { return "circle" }

func (r Rect) Area() float64      { return r.W * r.H }
func (r Rect) Perimeter() float64 { return 2 * (r.W + r.H) }
func (r Rect) Name() string       { return "rect" }

func (p *Polygon) Area() float64 {
	a := 0.0
	n := len(p.points)
	for i := range p.points {
		j := (i + 1) % n
		a += p.points[i][0]*p.points[j][1] - p.points[j][0]*p.points[i][1]
	}
	return math.Abs(a) / 2
}

func (p *Polygon) Perimeter() float64 {
	s := 0.0
	for i := range p.points {
		j := (i + 1) % len(p.points)
		s += math.Hypot(p.points[j][0]-p.points[i][0], p.points[j][1]-p.points[i][1])
	}
	return s
}

func (p *Polygon) Name() string { return p.label }

func (p *Polygon) Add(x, y float64) { p.points = append(p.points, [2]float64{x, y}) }

func total(shapes []Shape) float64 {
	t := 0.0
	for _, s := range shapes {
		t += s.Area()
	}
	return t
}

func describe(s Shape) string {
	switch v := s.(type) {
	case Circle:
		return fmt.Sprintf("circle r=%.1f", v.R)
	case *Polygon:
		return fmt.Sprintf("polygon %s with %d points", v.label, len(v.points))
	default:
		return "shape " + s.Name()
	}
}

func main() {
	tri := &Polygon{label: "tri"}
	tri.Add(0, 0)
	tri.Add(4, 0)
	tri.Add(0, 3)
	shapes := []Shape{Circle{R: 1}, Rect{W: 2, H: 3}, tri}
	var big Shape = Rect{W: 10, H: 10}
	shapes = append(shapes, big)
	sort.Slice(shapes, func(i, j int) bool { return shapes[i].Area() < shapes[j].Area() })
	for _, s := range shapes {
		fmt.Printf("%-8s %7.2f %7.2f %s\n", s.Name(), s.Area(), s.Perimeter(), describe(s))
	}
	fmt.Printf("total %.3f\n", total(shapes))
	names := []string{}
	for _, s := range shapes {
		names = append(names, strings.ToUpper(s.Name()))
	}
	fmt.Println(strings.Join(names, ","))
}
