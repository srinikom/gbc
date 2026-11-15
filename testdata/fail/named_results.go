package main

// Named results (M18): initialization and borrows.

type T struct{ name string }

func (t mut[T]) Drop() {}

func unassigned(ok bool) (t T) {
	if ok {
		t = T{"a"}
	}
	return // ERROR init "named result t may be unassigned at this return"
}

func show(r ref[int]) {}

func borrowed() (n int) {
	r := &n
	defer show(r)
	return 5 // ERROR borrow "cannot assign to n because it is borrowed"
}

func main() {}
