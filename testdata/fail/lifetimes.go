package main

// Borrows that outlive what they borrow. Returning a reference to a
// local or an owned parameter, and a reference variable declared without
// a value: gbcsyntax/fail/lifetimes_gbc.go.

import "fmt"

type S struct{ V int }

func good(s *S) *int { return &s.V }

//gbc:result borrows(a, b)
func good2(a *S, b *S) *int {
	if a.V > b.V {
		return &a.V
	}
	return &b.V
}

func main() {
	x0 := 0
	r := &x0
	{
		x := 5
		r = &x // ERROR lifetime "x does not live long enough"
	}
	fmt.Println(*r)

	y0 := S{}
	r2 := good(&y0)
	for i := 0; i < 2; i++ {
		s := S{i}
		if i == 1 {
			fmt.Println(*r2)
		}
		r2 = good(&s) // ERROR lifetime "s does not live long enough"
	}

	a := S{1}
	ra := good2(&a, &a)
	a.V = 2 // ERROR borrow "cannot assign to a.V because it is borrowed"
	fmt.Println(*ra)
}
