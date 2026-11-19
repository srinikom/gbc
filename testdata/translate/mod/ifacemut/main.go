package main

import (
	"fmt"
	"strings"

	sh "example.com/ifacemut/shapes"
)

type Rect struct {
	label string
	w, h  int
}

func (r *Rect) Scale(k int)  { r.w *= k; r.h *= k }
func (r *Rect) Area() int    { return r.w * r.h }
func (r *Rect) Name() string { return r.label }

type Square struct {
	label string
	side  int
}

func (s *Square) Scale(k int)  { s.side *= k }
func (s *Square) Area() int    { return s.side * s.side }
func (s *Square) Name() string { return s.label }

// describe takes a type of the renamed import in its signature.
func describe(xs []sh.Scaler) string {
	var names []string
	for _, x := range xs {
		names = append(names, x.Name())
	}
	return strings.Join(names, "+")
}

func main() {
	xs := []sh.Scaler{&Rect{label: "r", w: 2, h: 3}, &Square{label: "s", side: 4}}
	fmt.Println(describe(xs), sh.Total(xs))
	fmt.Println(strings.Join(sh.Grow(xs, 2), " "))
	fmt.Println(sh.Total(xs))
}
