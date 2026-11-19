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

func (r mut[Rect]) Scale(k int)  { r.w *= k; r.h *= k }
func (r ref[Rect]) Area() int    { return r.w * r.h }
func (r ref[Rect]) Name() string { return clone(r.label) }

type Square struct {
	label string
	side  int
}

func (s mut[Square]) Scale(k int)  { s.side *= k }
func (s ref[Square]) Area() int    { return s.side * s.side }
func (s ref[Square]) Name() string { return clone(s.label) }

// describe takes a type of the renamed import in its signature.
func describe(xs view[sh.Scaler]) string {
	var names []string
	for _i3 := range xs {
		x := &xs[_i3]
		names = append(names, x.Name())
	}
	return strings.Join(names[:], &"+")
}

func main() {
	xs := []sh.Scaler{&Rect{label: "r", w: 2, h: 3}, &Square{label: "s", side: 4}}
	fmt.Println(describe(xs[:]), sh.Total(xs[:]))
	fmt.Println(strings.Join(sh.Grow(mut(xs[:]), 2)[:], &" "))
	fmt.Println(sh.Total(xs[:]))
}
