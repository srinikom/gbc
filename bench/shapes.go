//go:build ignore

// Interface-heavy workload: dynamic dispatch over a slice of owned
// interface values (shared and mutating methods), type switches, and
// error values. The Go equivalent is bench/go/shapes.go.
package main

import (
	"errors"
	"fmt"
)

type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

type Circle struct{ R float64 }

func (c ref[Circle]) Area() float64   { return 3.14159 * c.R * c.R }
func (c mut[Circle]) Scale(f float64) { c.R *= f }

type Rect struct{ W, H float64 }

func (r ref[Rect]) Area() float64   { return r.W * r.H }
func (r mut[Rect]) Scale(f float64) { r.W *= f; r.H *= f }

type Tri struct{ B, H float64 }

func (t ref[Tri]) Area() float64   { return t.B * t.H / 2 }
func (t mut[Tri]) Scale(f float64) { t.B *= f; t.H *= f }

func total(shapes view[Shape]) float64 {
	t := 0.0
	for i := range shapes {
		t += shapes[i].Area()
	}
	return t
}

func check(x float64) error {
	if x < 0 {
		return errors.New("negative")
	}
	return nil
}

func main() {
	shapes := []Shape{}
	for i := 0; i < 1000; i++ {
		f := float64(i%10 + 1)
		switch i % 3 {
		case 0:
			shapes = append(shapes, &Circle{f})
		case 1:
			shapes = append(shapes, &Rect{f, f + 1})
		default:
			shapes = append(shapes, &Tri{f, f * 2})
		}
	}
	sum := 0.0
	circles := 0
	for round := 0; round < 20000; round++ {
		for i := range shapes {
			if round%2 == 0 {
				shapes[i].Scale(1.0001)
			} else {
				shapes[i].Scale(1 / 1.0001)
			}
		}
		sum += total(shapes[:])
		if round%100 == 0 {
			for i := range shapes {
				switch shapes[i].(type) {
				case Circle:
					circles++
				}
			}
		}
		if err := check(sum); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Printf("%.0f %d\n", sum, circles)
}
