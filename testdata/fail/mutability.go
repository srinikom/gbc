package main

type P struct{ X int }

func (p mut[P]) Set(v int) { p.X = v }

func (p ref[P]) Get() int { return p.X }

func write(p ref[P]) {
	p.X = 1 // ERROR mutability "cannot assign to p.X, which is behind a shared reference"
}

func borrowMut(p ref[P]) {
	m := mut(p.X) // ERROR mutability "cannot borrow p.X as mutable, as it is behind a shared reference"
	_ = m
}


func slice(s ref[[]int]) {
	(*s)[0] = 1 // ERROR mutability "behind a shared reference"
}

func main() {}
