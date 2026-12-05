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

//gbc:param name=ref
func New(name string, w, h int) Shape {
	return Shape{Name: name, W: w, H: h}
}

//gbc:recv mut
//gbc:param t=own
func (s *Shape) Tag(t string) { s.tags = append(s.tags, t) }

//gbc:recv ref
func (s *Shape) Area() int { return s.W * s.H }

//gbc:recv ref
func (s *Shape) Label() string {
	return strings.ToUpper(s.Name) + " [" + strings.Join(s.tags, ",") + "]"
}

//gbc:recv mut
func (s *Shape) Scale(by units.Scale) {
	s.W = by.Apply(s.W)
	s.H = by.Apply(s.H)
}

// Largest returns a borrow of the largest shape (or false when empty).
//
//gbc:param xs=view
func Largest(xs []Shape) (int, bool) {
	best := -1
	for i := range xs {
		if best < 0 || xs[i].Area() > xs[best].Area() {
			best = i
		}
	}
	return best, best >= 0
}

//gbc:param xs=view
func Sum[T int | float64](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}
