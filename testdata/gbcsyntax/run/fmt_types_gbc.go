//go:build gbc

package main

// %T of GBC-only types prints their GBC spelling (M22,
// docs/design/0024-go-compat-gaps.md decision 2), without lifetimes.

import (
	"errors"
	"fmt"
)

type P struct{ X int }

type Node struct{ v int }

type Holder[T any] struct{ v T }

func show(v view[int], m mutview[int], r ref[P], w mut[P]) {
	fmt.Printf("%T %T %T %T\n", v, m, r, w)
	f := "%T|%T|%T|%T\n" // run-time format
	fmt.Printf(f, v, m, r, w)
}

func pick(xs view[P]) ref[P] { return &xs[0] }

func main() {
	xs := []int{1, 2, 3}
	ys := []int{4}
	p := P{1}
	q := P{2}
	show(xs[:], mut(ys[:]), &p, mut(q))
	ps := []P{{5}}
	fmt.Printf("%T %v\n", pick(ps[:]), pick(ps[:]).X)

	mu := mutex(0)
	n := rc(Node{1})
	c := rc(cell(Node{2}))
	a := arc(mutex([]string{}))
	fmt.Printf("%T %T %T %T %T\n", mu, &mu, n, c, a)

	g := &func() int { return 1 }
	k := func(a int, b ...string) (int, error) { return a, nil }
	fmt.Printf("%T|%T\n", g, k)

	var e error = errors.New("x")
	var any1 any = &Holder[mutex[int]]{mutex(1)}
	fmt.Printf("%T %T %T\n", e, any1, Holder[*P]{&P{3}})
}
