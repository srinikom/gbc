package main

type P struct{ X int }

func (p *P) Set(v int) { p.X = v }

func (p *P) Get() int { return p.X }

//gbc:param p=ref
func write(p *P) {
	p.X = 1 // ERROR mutability "cannot assign to p.X, which is behind a shared reference"
}

//gbc:param p=ref
func borrowMut(p *P) {
	m := &p.X // ERROR mutability "cannot borrow p.X as mutable, as it is behind a shared reference"
	*m = 2
}

//gbc:param s=ref
func slice(s *[]int) {
	(*s)[0] = 1 // ERROR mutability "behind a shared reference"
}

func main() {}
