package main

import "fmt"

type Res struct{ Data []int }

func consume(r Res) {}

func main() {
	a := []int{1}
	b := a
	fmt.Println(len(a)) // ERROR move "use of moved value: a"
	_ = b
	r := Res{}
	consume(r)
	consume(r) // ERROR move "use of moved value: r"
	s := "x"
	t := s + "y"
	u := t
	fmt.Println(t) // ERROR move "use of moved value: t"
	fmt.Println(u, s)
	p := &Res{}
	q := p
	fmt.Println(p.Data) // ERROR move "use of moved value: p"
	_ = q
}

func blank() {
	s := "x"
	t := s
	_ = s // ERROR move "use of moved value: s"
	_ = t
}
