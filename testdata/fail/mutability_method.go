package main

type P struct{ X int }

func (p mut[P]) Set(v int) { p.X = v }

func method(p ref[P], q mut[P]) {
	q.Set(1) // fine: exclusive reference
	p.Set(3) // ERROR mutability "cannot call method P.Set with mut receiver through a shared reference"
}

func main() {}
