package main

type P struct{ X int }

func (p *P) Set(v int) { p.X = v }

//gbc:param p=ref q=mut
func method(p *P, q *P) {
	q.Set(1) // fine: exclusive reference
	p.Set(3) // ERROR mutability "cannot call method P.Set with mut receiver through a shared reference"
}

func main() {}
