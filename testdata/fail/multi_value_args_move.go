package main

// f(g()): arguments of g move as usual, and reference results keep their
// loans through f (M22, docs/design/0024-go-compat-gaps.md).

import "fmt"

type R struct{ name string }

func (r mut[R]) Drop() {}

func split(r R) (R, R)            { return r, R{"copy"} }
func both(a R, b R)               {}
func peek(r ref[R]) (ref[R], int) { return r, 1 }
func sel(a ref[R], n int) ref[R]  { return a }

func main() {
	r := R{"r"}
	both(split(r))
	fmt.Println(r.name) // ERROR move "use of moved value: r"

	p := R{"p"}
	s := sel(peek(&p))
	q := p // ERROR borrow "cannot move out of p because it is borrowed"
	fmt.Println(s.name, q.name)
}
