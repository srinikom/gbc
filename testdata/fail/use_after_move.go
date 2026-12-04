package main

import "fmt"

type Res struct{ Data []int }

//gbc:param r=own
func consume(r Res) {}

func main() {
	a := []int{1}
	//gbc:move
	b := a
	fmt.Println(len(a)) // ERROR translate "use of moved value: a"
	_ = b
	r := Res{}
	//gbc:move
	consume(r)
	consume(r) // ERROR translate "use of moved value: r"
	s := "x"
	t := s + "y"
	//gbc:move
	u := t
	fmt.Println(t) // ERROR translate "use of moved value: t"
	fmt.Println(u, s)
	p := &Res{}
	//gbc:move
	q := p
	fmt.Println(p.Data) // ERROR translate "use of moved value: p"
	_ = q
}

func blank() {
	s := "x"
	//gbc:move
	t := s
	_ = s // ERROR translate "use of moved value: s"
	_ = t
}
