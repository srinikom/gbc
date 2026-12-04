package main

// Named results (M18): initialization and borrows.

type T struct{ name string }

//gbc:drop
func (t *T) Drop() {}

func unassigned(ok bool) (t T) {
	if ok {
		t = T{"a"}
	}
	return // ERROR init "named result t may be unassigned at this return"
}

// an early bare return before the assignment: not a move of t
func early(ok bool) (t T) {
	if ok {
		return // ERROR init "named result t may be unassigned at this return"
	}
	t = T{"b"}
	return
}

//gbc:param t=own
func sink(t T) {}

// a real move before a return is reported as one (with its site)
func movedOut(ok bool) (t T) {
	t = T{"c"}
	if ok {
		//gbc:move
		sink(t)
		return // ERROR move "use of moved value: t"
	}
	return
}

func show(r *int) {}

func borrowed() (n int) {
	r := &n
	defer show(r)
	return 5 // ERROR borrow "cannot assign to n because it is borrowed"
}

func main() {}
