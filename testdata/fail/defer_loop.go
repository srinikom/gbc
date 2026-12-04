package main

import "fmt"

// Deferred calls in loops (M20): a deferred call keeps its arguments'
// borrows until it runs at function exit, so every iteration adds loans.

type R struct{ id int }

//gbc:drop
func (r *R) Drop() {}

//gbc:param r=own
func use(r R)     {}
func show(p *int) {}
func bump(p *int) { *p++ }

func bodyVar(xs []int) {
	for i := range xs {
		v := xs[i]
		defer show(&v) // ERROR lifetime "v does not live long enough"
	}
}

func capture() {
	for i := 0; i < 3; i++ {
		defer func() { fmt.Println(i) }() // ERROR init "deferred function literal uses i"
	}
}

func twiceMut() {
	x := 0
	for i := 0; i < 3; i++ {
		defer bump(&x) // ERROR borrow "cannot borrow x as mutable more than once at a time"
	}
}

func moved() {
	r := R{1}
	for i := 0; i < 2; i++ {
		//gbc:move
		defer use(r) // ERROR move "use of moved value: r"
	}
}

func grow() {
	xs := []int{1, 2}
	for i := range xs {
		defer show(&xs[i])
	}
	xs = append(xs, 3) // ERROR borrow "cannot assign to xs because it is borrowed"
}

func fnValue() {
	f := func() {}
	for i := 0; i < 2; i++ {
		//gbc:move
		defer f() // ERROR move "use of moved value: f"
	}
}

func gotoLoop() {
	x, n := 0, 0
again:
	defer bump(&x) // ERROR borrow "cannot borrow x as mutable more than once at a time"
	n++
	if n < 3 {
		goto again
	}
}

func main() {
	bodyVar([]int{1})
	capture()
	twiceMut()
	moved()
	grow()
	fnValue()
	gotoLoop()
}
