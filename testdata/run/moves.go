// gocompat
package main

import "fmt"

type Resource struct {
	Name string
	Data []int
}

//gbc:param r=own
func consume(r Resource) int { return len(r.Data) }

func produce(name string, n int) Resource {
	r := Resource{Name: name}
	for i := 0; i < n; i++ {
		r.Data = append(r.Data, i)
	}
	return r
}

type Pair struct {
	A, B string
}

func pick(cond bool) string {
	a := "left"
	b := "right"
	if cond {
		return a // b is destroyed on this path, a moved out
	}
	return b
}

func main() {
	r := produce("first", 3)
	n := consume(r) // r moved
	r = produce("second", 5)
	fmt.Println(n, r.Name, len(r.Data))
	// partial move: take one field, the rest is still cleaned up
	p := Pair{A: "alpha", B: "beta"}
	a := p.A
	fmt.Println(a, p.B)
	p.A = "again" // re-initialize the moved field
	fmt.Println(p)
	// conditional move: cleanup at the join must not double free
	s := "maybe"
	for i := 0; i < 3; i++ {
		t := s
		if i == 1 {
			u := t
			fmt.Println("moved", u)
		}
	}
	fmt.Println(pick(true), pick(false))
	// moving a box between owners
	b := &Resource{Name: "boxed"}
	c := b
	c.Data = append(c.Data, 42)
	fmt.Println(c.Name, c.Data)
	// moving out of a box
	inner := *c
	fmt.Println(inner.Name, inner.Data)
	// swap with tuple assignment
	x, y := "x", "y"
	x, y = y, x
	fmt.Println(x, y)
}
