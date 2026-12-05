package main

// Regression: a ref[P] and a box *P have the same C type; printing both in
// one program used one formatter for both, so a nil *P printed after a
// ref[P] was dereferenced (segfault) and a box printed without '&'.
// show's read-only *P parameter is lowered to ref[P] (and &p to a borrow);
// the boxes are the *P values of &P{...}. GBC prints a reference as its
// value ({7}) where Go prints a pointer (&{7}), so this is not gocompat.

import "fmt"

type P struct{ X int }

func show(r *P) { fmt.Println(r) }

func main() {
	p := P{7}
	show(&p)
	fmt.Println([]*P{&P{4}, nil})
	var q *P
	fmt.Println(q, &P{5})
}
