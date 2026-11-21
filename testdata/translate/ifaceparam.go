// Struct values passed to an interface parameter that is only read
// (M37): GBC borrows them (&r as ref[geometry]) instead of boxing a
// copy; printing an interface value holding a struct stored by value
// goes through a _show helper so it prints {3 4} like Go, not &{3 4}.
package main

import (
	"fmt"
	"math"
)

type geometry interface {
	area() float64
	perim() float64
}

type rect struct{ width, height float64 }

type circle struct{ radius float64 }

func (r rect) area() float64    { return r.width * r.height }
func (r rect) perim() float64   { return 2*r.width + 2*r.height }
func (c circle) area() float64  { return math.Pi * c.radius * c.radius }
func (c circle) perim() float64 { return 2 * math.Pi * c.radius }

func measure(g geometry) {
	fmt.Println(g)
	fmt.Printf("%v %.2f %.2f\n", g, g.area(), g.perim())
}

func main() {
	r := rect{width: 3, height: 4}
	c := circle{radius: 5}
	measure(r)
	measure(c)
	shapes := []geometry{rect{1, 2}, circle{1}}
	for _, s := range shapes {
		fmt.Println(s, s.area())
	}
	var any1 any = r
	fmt.Println(any1)
}
