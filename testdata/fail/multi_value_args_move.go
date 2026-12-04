package main

// f(g()): arguments of g move as usual, and reference results keep their
// loans through f (M22, docs/design/0024-go-compat-gaps.md).

import "fmt"

type R struct{ name string }

//gbc:drop
func (r *R) Drop() {}

//gbc:param r=own
func split(r R) (R, R) { return r, R{"copy"} }

//gbc:param a=own b=own
func both(a R, b R) {}

//gbc:result borrows(r)
func peek(r *R) (*R, int) { return r, 1 }

//gbc:result borrows(a)
//gbc:param a=ref
func sel(a *R, n int) *R { return a }

func main() {
	r := R{"r"}
	//gbc:move
	both(split(r))
	fmt.Println(r.name) // ERROR move "use of moved value: r"

	p := R{"p"}
	s := sel(peek(&p))
	//gbc:move
	q := p // ERROR borrow "cannot move out of p because it is borrowed"
	fmt.Println(s.name, q.name)
}
