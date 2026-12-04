package main

// Borrows and moves across goto and labeled branches (M16): the borrow
// checker sees the jumps as control flow.

func backBorrow() {
	xs := []int{1}
	r := &xs
	n := 0
top:
	println(len(*r))   // the borrow is used again after the jump back
	xs = append(xs, n) // ERROR translate "cannot assign to xs because it is borrowed"
	n++
	if n < 3 {
		goto top
	}
}

func moveInGotoLoop() {
	s := "x"
	n := 0
again:
	//gbc:move
	t := s // ERROR translate "use of moved value: s"
	_ = t
	n++
	if n < 2 {
		goto again
	}
}

func continueAfterMove() {
	s := "x"
outer:
	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			//gbc:move
			u := s // ERROR translate "use of moved value: s"
			_ = u
			continue outer
		}
	}
}

func main() {}
