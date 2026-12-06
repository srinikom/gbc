//go:build gbc

package main

// Defined owning closure types (docs/design/0063-translator-corpus-gaps-2.md
// decision 7, the GBC form of Go's type F func(...)): Go's
// assignability between *func(...) and a defined type with that
// underlying type, both ways, the conversion F(f) of a closure or a
// named function, nil and calls.

import "fmt"

type Op *func(a, b int) int

type Opt *func(t mut[T])

type T struct {
	n  int
	op Op
}

func add(a, b int) int { return a + b }

func withN(n int) Opt {
	return &func(t mut[T]) { t.n = n }
}

func apply(t mut[T], o Opt) {
	o(t)
}

func unnamed(f *func(a, b int) int) int { return f(10, 2) }

func main() {
	var o Op = &func(a, b int) int { return a * b }
	var p Op
	fmt.Println(o(2, 3), p == nil, o != nil)
	t := T{op: o}
	apply(mut(t), withN(5))
	fmt.Println(t.n, t.op(4, 5))
	q := Op(add)
	fmt.Println(q(1, 2))
	var u *func(a, b int) int = &func(a, b int) int { return a - b }
	r := Op(u)
	fmt.Println(r(5, 3))
	fmt.Println(unnamed(r))
	var s Op = add
	fmt.Println(s(7, 8))
}
