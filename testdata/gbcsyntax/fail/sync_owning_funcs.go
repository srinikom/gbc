//go:build gbc

package main

// Owning function literals converted to a thread-safe owning closure
// *func(sync, ...) (docs/design/0078-os-net-http-slog-coverage.md
// decision 3 (C)) are checked as 0048 decision 3d's borrowing ones: the
// body may not write, take, mutably borrow or exclusively call a
// capture, and every capture must be thread-safe. The type checker's
// rejections are in sync_owning_funcs_types.go.

type F *func(sync, n int) int

func writes() F {
	total := 0
	return F(&func(n int) int { // ERROR send "cannot use this function literal as a thread-safe owning closure (*func(sync, int) int): it changes total, which the goroutines calling it would share"
		total += n
		return total
	})
}

func takes() F {
	s := []int{1}
	return F(&func(n int) int { // ERROR send "it changes s, which the goroutines calling it would share"
		t := take(s)
		return len(t)
	})
}

func mutBorrow() F {
	xs := []int{1, 2}
	return F(&func(n int) int { // ERROR send "it changes xs, which the goroutines calling it would share"
		m := mut(xs)
		m[0] = n
		return 0
	})
}

func callsPlain() F {
	g := &func(n int) int { return n }
	return F(&func(n int) int { // ERROR send "it calls g, which is not thread-safe (its calls may update what it captures)"
		return g(n)
	})
}

func cellCapture() *func(sync, n int) int {
	c := cell(5)
	var f *func(sync, n int) int = &func(n int) int { // ERROR send "it captures c (type cell[int]): it contains a cell[int], which checks its borrows without synchronization"
		return n + *c.Borrow()
	}
	return f
}

func main() {}
