package main

import "fmt"

type P struct{ X, Y int }

func use(p *P) {}

func usem(p *P) { p.X++ }

func main() {
	p := P{1, 2}
	m := &p
	r := &p // ERROR borrow "cannot borrow p as shared because it is also borrowed as mutable"
	m.X = 1
	use(r)

	q := P{}
	m1 := &q
	m2 := &q // ERROR borrow "cannot borrow q as mutable more than once at a time"
	m1.X = 2
	usem(m2)

	z := P{}
	s := &z
	z.X = 5 // ERROR borrow "cannot assign to z.X because it is borrowed"
	use(s)

	w := P{}
	sw := &w
	mw := &w // ERROR borrow "cannot borrow w as mutable because it is also borrowed as shared"
	use(sw)
	usem(mw)

	v := P{}
	mv := &v
	fmt.Println(v.X) // ERROR borrow "cannot use v.X because it is mutably borrowed"
	usem(mv)

	k := []int{1}
	rk := &k
	//gbc:move
	k2 := k // ERROR borrow "cannot move out of k because it is borrowed"
	fmt.Println(len(*rk), k2)

	o := P{}
	f(&o, &o) // ERROR borrow "cannot borrow o as shared"
}

//gbc:param a=mut b=ref
func f(a *P, b *P) {}
