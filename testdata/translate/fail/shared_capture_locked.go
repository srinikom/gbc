package main

// //gbc:shared on captured variables of other Copy types (M56,
// docs/design/0046-shared-captures.md decisions 3, 5): the uses a
// locked handle cannot express are rejected.

import "fmt"

type point struct{ x, y int }

func (p *point) grow() bool { p.x++; return p.x < 3 }

func addressTaken() {
	//gbc:shared
	p := point{}
	fs := []func(){func() { p.x++ }}
	fs[0]()
	q := &p.y // CANNOT "p is captured by a function literal that outlives its statement and changed while other code uses it; GBC shares it as arc[mutex[point]], but its address is taken here"
	fmt.Println(*q)
}

func sliced() {
	//gbc:shared
	a := [3]float64{}
	fs := []func(){func() { a[0] = 1 }}
	fs[0]()
	s := a[:] // CANNOT "it is sliced here (the slice would share the array outside the lock)"
	fmt.Println(s)
}

func inCondition() {
	//gbc:shared
	p := point{}
	fs := []func(){func() { p.y++ }}
	fs[0]()
	for p.grow() { // CANNOT "p is shared (//gbc:shared, arc[mutex[point]]) and changed in a condition, tag or range clause here: change it in a statement of its own"
	}
	fmt.Println(p)
}

func postTwice() {
	//gbc:shared
	f := 0.5
	fs := []func(){func() { f *= 3 }}
	fs[0]()
	for i := 0; i < 2; f = f + 1 { // CANNOT "write this statement's uses of f as separate statements (each takes the lock)"
		i++
	}
	fmt.Println(f)
}

func withoutDirective() {
	g := 0.5
	fs := []func(){func() {
		g *= 3 // CANNOT "mark the variable //gbc:shared to share it"
	}}
	fs[0]()
	fmt.Println(g)
}

func main() {
	addressTaken()
	sliced()
	inCondition()
	postTwice()
	withoutDirective()
}
