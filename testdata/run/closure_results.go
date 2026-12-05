// gocompat
package main

// Values returned by calls of borrowing closures that cannot hold a
// borrow (strings, ints) may be stored behind mut parameters: they do not
// inherit the closure's borrows (regression test).

import "fmt"

func apply(xs []string, f func(s string) string) {
	for i := range xs {
		xs[i] = f(xs[i])
	}
}

func fill(xs *[]int, f func(n int) int) {
	for i := range *xs {
		(*xs)[i] = f(i)
	}
}

type pair struct{ a, b string }

func set(p *pair, f func() string) { p.b = f() }

func main() {
	xs := []string{"a", "b"}
	suffix := "!"
	apply(xs[:], func(s string) string { return s + suffix })
	ns := make([]int, 3)
	k := 10
	fill(&ns, func(n int) int { return n * k })
	p := pair{a: "x"}
	set(&p, func() string { return suffix + suffix })
	fmt.Println(xs, ns, p.a, p.b)
}
