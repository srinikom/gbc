//go:build gbc

package main

// %#v where GBC differs from Go by design (M22,
// docs/design/0024-go-compat-gaps.md decision 4): boxes nested in values
// print as &main.P{...} (Go prints an address), GBC-only types keep their
// GBC spelling, and references print the value they refer to.

import (
	"errors"
	"fmt"
)

type P struct{ X int }

type Node struct {
	V    int
	Next *Node
}

type Holder struct {
	Err error
	Box *P
}

func show(v view[int], m mutview[string], r ref[P]) {
	fmt.Printf("%#v %#v %#v\n", v, m, r)
}

func main() {
	list := &Node{1, &Node{2, nil}}
	fmt.Printf("%#v\n", list)
	h := Holder{errors.New("bad"), &P{3}}
	fmt.Printf("%#v\n", h)
	fmt.Printf("%#v\n", []*P{&P{4}, nil})
	fmt.Printf("%#v\n", map[string]*P{"k": &P{5}})
	var items []any
	items = append(items, &P{6})
	fmt.Printf("%#v\n", items)

	xs := []int{1, 2}
	ss := []string{"a", "b"}
	p := P{7}
	show(xs[:], mut(ss[:]), &p)
	f := "%#v|%#v\n"
	fmt.Printf(f, xs[1:], &p)
}
