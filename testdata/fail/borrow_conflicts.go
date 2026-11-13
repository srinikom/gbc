package main

import "fmt"

type P struct{ X, Y int }

func use(p ref[P]) {}

func usem(p mut[P]) {}

func main() {
	p := P{1, 2}
	m := mut(p)
	r := &p // ERROR borrow "cannot borrow p as shared because it is also borrowed as mutable"
	m.X = 1
	use(r)

	q := P{}
	m1 := mut(q)
	m2 := mut(q) // ERROR borrow "cannot borrow q as mutable more than once at a time"
	m1.X = 2
	usem(m2)

	z := P{}
	s := &z
	z.X = 5 // ERROR borrow "cannot assign to z.X because it is borrowed"
	use(s)

	w := P{}
	sw := &w
	mw := mut(w) // ERROR borrow "cannot borrow w as mutable because it is also borrowed as shared"
	use(sw)
	usem(mw)

	v := P{}
	mv := mut(v)
	fmt.Println(v.X) // ERROR borrow "cannot use v.X because it is mutably borrowed"
	usem(mv)

	k := []int{1}
	rk := &k
	k2 := k // ERROR borrow "cannot move out of k because it is borrowed"
	fmt.Println(len(*rk), k2)

	o := P{}
	f(mut(o), &o) // ERROR borrow "cannot borrow o as shared"
}

func f(a mut[P], b ref[P]) {}
