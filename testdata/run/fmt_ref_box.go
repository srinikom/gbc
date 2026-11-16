package main

// Regression: a ref[P] and a box *P have the same C type; printing both in
// one program used one formatter for both, so a nil *P printed after a
// ref[P] was dereferenced (segfault) and a box printed without '&'.

import "fmt"

type P struct{ X int }

func show(r ref[P]) { fmt.Println(r) }

func main() {
	p := P{7}
	show(&p)
	fmt.Println([]*P{&P{4}, nil})
	var q *P
	fmt.Println(q, &P{5})
}
