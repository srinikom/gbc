//go:build gbc

package main

// A *func(sync, ...) (docs/design/0078-os-net-http-slog-coverage.md
// decision 3 (C)) is made only from an owning function literal or a
// named function: a *func value of unknown captures is rejected, and an
// owning closure still cannot capture an rc handle or a borrow.

type F *func(sync, n int) int

func param(g *func(n int) int) F {
	return F(g) // ERROR send "cannot use g (type *func(int) int) as type F in conversion: its captures are not known here"
}

func local() *func(sync, n int) int {
	g := &func(n int) int { return n }
	var h *func(sync, n int) int = g // ERROR send "cannot use g (type *func(int) int) as type *func(sync, int) int in variable declaration: its captures are not known here"
	return h
}

func rcCapture() F {
	r := rc(5)
	return F(&func(n int) int { return n + *r }) // ERROR send "owning closure cannot capture r (type rc[int])"
}

func borrowed(p ref[int]) F {
	return F(&func(n int) int { return n + *p }) // ERROR lifetime "owning closure cannot capture p (type ref[int])"
}

func main() {}
