package main

// References and views declared before they are assigned
// (docs/design/0047-deferred-references-and-held-guards.md): what Go's
// nil zero value and garbage collector hide is an error once the
// variable is a reference. A use on a path that never assigned, a
// referent that dies or moves while the reference (or a deferred call
// holding it) lives, and a write while a view is live. Paths that
// disagree (a borrow and an owned value): translate/fail/declrefs_mixed.go.

import "fmt"

type Item struct {
	name  string
	count int
}

func show(p *Item) { fmt.Println(p.name, p.count) }

func uninitOnePath(c bool) {
	x := 1
	var q *int
	if c {
		q = &x
	}
	fmt.Println(*q) // ERROR init "use of possibly uninitialized q"
}

func uninitLoop(s []int, n int) int {
	var head []int
	for i := 0; i < n; i++ {
		head = s[:i]
	}
	return len(head) // ERROR init "use of possibly uninitialized head"
}

func blockScoped() {
	var q *int
	{
		y := 2
		q = &y // ERROR lifetime "y does not live long enough"
	}
	fmt.Println(*q)
}

func deferredBlockScoped() {
	var p *Item
	{
		it := Item{"t", 1}
		p = &it // ERROR lifetime "it does not live long enough"
		defer show(p)
	}
}

func deferredMoved() {
	it := Item{"m", 1}
	var p *Item
	p = &it
	defer show(p)
	//gbc:move
	kept := it // ERROR borrow "cannot move out of it because it is borrowed"
	fmt.Println(kept.name)
}

func deferredReassigned() {
	it := Item{"r", 1}
	var p *Item
	p = &it
	defer show(p)
	it = Item{"s", 2} // ERROR borrow "cannot assign to it because it is borrowed"
}

func writeWhileViewed() {
	s := []int{1, 2, 3}
	var v []int
	v = s[1:]
	s[0] = 9 // ERROR borrow "cannot assign to s[_] because it is borrowed"
	fmt.Println(v)
}

func main() {
	uninitOnePath(true)
	fmt.Println(uninitLoop([]int{1}, 1))
	blockScoped()
	deferredBlockScoped()
	deferredMoved()
	deferredReassigned()
	writeWhileViewed()
}
