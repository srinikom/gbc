// Package shapes is a library (no package main, no func main): gbc check
// type- and borrow-checks it and its imports without generating code
// (docs/design/0031-translate-modules.md decision 3).
package shapes

import (
	"strings"

	"example.com/shapes/units"
)

type Shape struct {
	Name string
	W, H int
	tags []string
}

func New(name ref[string], w, h int) Shape {
	return Shape{Name: clone(*name), W: w, H: h}
}

func (s mut[Shape]) Tag(t string) { s.tags = append(s.tags, t) }

func (s ref[Shape]) Area() int { return s.W * s.H }

func (s ref[Shape]) Label() string {
	return strings.ToUpper(&s.Name) + " [" + strings.Join(&s.tags, &",") + "]"
}

func (s mut[Shape]) Scale(by units.Scale) {
	s.W = by.Apply(s.W)
	s.H = by.Apply(s.H)
}

// Largest returns a borrow of the largest shape (or false when empty).
func Largest(xs view[Shape]) (int, bool) {
	best := -1
	for i := range xs {
		if best < 0 || xs[i].Area() > xs[best].Area() {
			best = i
		}
	}
	return best, best >= 0
}

func Sum[T int | float64](xs view[T]) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}
