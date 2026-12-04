package main

import "fmt"

type Pair struct{ A, B string }

func take2(p Pair) {}

func cond(c bool) {
	s := "v"
	if c {
		//gbc:move
		t := s
		_ = t
	}
	fmt.Println(s) // ERROR translate "use of moved value: s"
}

func loop() {
	s := "v"
	for i := 0; i < 2; i++ {
		//gbc:move
		t := s // ERROR translate "use of moved value: s"
		_ = t
	}
}

func partial() {
	p := Pair{"a", "b"}
	a := p.A
	fmt.Println(p.B, a) // fine: B is still owned
	take2(p)            // ERROR translate "use of partially moved value: p"
}

func reinit() {
	s := "v"
	t := s
	s = "w" // re-initialized
	fmt.Println(s, t)
}

func main() {
	cond(true)
	loop()
	partial()
	reinit()
}
