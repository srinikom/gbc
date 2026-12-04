//go:build gbc

package main

// Returning what a borrowing closure parameter returns: the result
// borrows the closure's captures, which live in the caller.

import "fmt"

func call(f func(ref[int]) ref[int], p ref[int]) ref[int] { return f(p) }

func callm(f func() mut[int]) mut[int] { return f() }

func first(f func(view[string]) ref[string], xs view[string]) ref[string] { return f(xs) }

func main() {
	x := 5
	id := func(r ref[int]) ref[int] { return r }
	fmt.Println(*call(id, &x))

	n := 1
	cell := func() mut[int] { return mut(n) }
	r := callm(cell)
	*r += 41
	fmt.Println(n)

	names := []string{"ada", "bob"}
	last := func(v view[string]) ref[string] { return &v[len(v)-1] }
	fmt.Println(*first(last, names[:]))
}
