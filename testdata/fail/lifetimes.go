package main

import "fmt"

type S struct{ V int }

func local() ref[int] {
	x := 1
	return &x // ERROR lifetime "cannot return a reference to local variable x"
}

func param(s S) ref[int] {
	return &s.V // ERROR lifetime "parameter s is owned by this function"
}

func boxed(b *S) ref[int] {
	return &b.V // ERROR lifetime "parameter b is owned by this function"
}

func good(s ref[S]) ref[int] { return &s.V }

func good2(a ref[S], b ref[S]) ref[int] {
	if a.V > b.V {
		return &a.V
	}
	return &b.V
}

func main() {
	var r ref[int]
	{
		x := 5
		r = &x // ERROR lifetime "x does not live long enough"
	}
	fmt.Println(*r)

	var r2 ref[int]
	for i := 0; i < 2; i++ {
		s := S{i}
		if i == 1 {
			fmt.Println(*r2) // ERROR init "use of possibly uninitialized r2"
		}
		r2 = good(&s) // ERROR lifetime "s does not live long enough"
	}

	a := S{1}
	ra := good2(&a, &a)
	a.V = 2 // ERROR borrow "cannot assign to a.V because it is borrowed"
	fmt.Println(*ra)
}
