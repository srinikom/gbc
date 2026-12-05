// A variable declared without a value is a reference only when every
// assignment borrows (docs/design/0047-deferred-references-and-held-
// guards.md decision 3): a borrow on one path and an owned value on
// another is an error at the owned value, never an owning variable with
// a silent copy of the borrowed one. Variables that escape or meet nil:
// declrefs_kept.go.
package main

import "fmt"

type Item struct{ n int }

func mixed(c bool) {
	x := 1
	var q *int
	if c {
		q = &x
	} else {
		q = new(int) // CANNOT "q is assigned a borrow (&x, line 17) and an owned value here"
	}
	fmt.Println(*q)
}

func mixedSlice(c bool) {
	s := []int{1, 2}
	var w []int
	if c {
		w = s[1:]
	} else {
		w = make([]int, 1) // CANNOT "w is assigned a borrow (s[1:], line 28) and an owned value here"
	}
	fmt.Println(w, s)
}

func mixedLiteral(c bool) {
	it := Item{1}
	var p *Item
	if c {
		p = &Item{2} // CANNOT "p is assigned a borrow (&it, line 41) and an owned value here"
	}
	p = &it
	fmt.Println(p.n)
}

func main() {
	mixed(true)
	mixedSlice(true)
	mixedLiteral(true)
}
