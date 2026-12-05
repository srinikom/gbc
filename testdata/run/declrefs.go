// gocompat
package main

// References and views declared before they are assigned
// (docs/design/0047-deferred-references-and-held-guards.md decisions
// 1-4): var q *T / var s []T whose every assignment borrows become
// ref/mut/view/mutview. They own nothing: the destructor counter stays
// 0 while the values live, through the normal path, an early return, a
// deferred call and a panic (no reference destroys what it refers to).

import (
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct {
	name  string
	count int
}

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// larger picks one of two borrowed parameters (ref).
func larger(a, b *Res) string {
	var big *Res
	if a.count > b.count {
		big = a
	} else {
		big = b
	}
	return big.name
}

// resetLarger writes through the chosen one (mut).
func resetLarger(a, b *Res) {
	var big *Res
	if a.count > b.count {
		big = a
	} else {
		big = b
	}
	big.count = 0
}

// pick returns a pointer into its slice (a borrowing result, 0025).
func pick(rs []Res, name string) *Res {
	for i := range rs {
		if rs[i].name == name {
			return &rs[i]
		}
	}
	return &rs[0]
}

// bumpTail writes through a sub-slice chosen on two paths (mutview).
func bumpTail(s []int) {
	var w []int
	if len(s) > 2 {
		w = s[1:]
	} else {
		w = s[:]
	}
	for i := range w {
		w[i] += 10
	}
}

// sumHead reads a sub-slice (view) chosen on two paths.
func sumHead(s []int, n int) int {
	var head []int
	if n < len(s) {
		head = s[:n]
	} else {
		head = s
	}
	t := 0
	for _, x := range head {
		t += x
	}
	return t
}

// early returns before the second assignment is used.
func early(rs []Res, stop bool) string {
	var cur *Res
	cur = &rs[0]
	if stop {
		return cur.name
	}
	cur = &rs[1]
	return cur.name
}

func show(r *Res) { fmt.Println("deferred", r.name, r.count) }

// deferred keeps the reference in a deferred call: Go evaluates r at
// the defer and prints the referent at return.
func deferred(a, b *Res) {
	var r *Res
	if a.count > b.count {
		r = a
	} else {
		r = b
	}
	defer show(r)
	fmt.Println("body", r.name)
}

func panics(rs []Res) (msg string) {
	defer func() {
		if e := recover(); e != nil {
			msg = fmt.Sprint("recovered ", e)
		}
	}()
	var r *Res
	r = &rs[0]
	if r.count >= 0 {
		panic(r.name)
	}
	return "no panic"
}

func main() {
	{
		rs := []Res{{"a", 1}, {"b", 2}, {"c", 3}}
		p, q := Res{"p", 4}, Res{"q", 5}
		fmt.Println(larger(&p, &q))
		resetLarger(&p, &q)
		fmt.Println(p.count, q.count)

		var cur *Res
		cur = pick(rs, "b")
		cur.count += 5
		fmt.Println(rs[1].name, rs[1].count)

		var x, y int = 1, 2
		var n *int
		if x < y {
			n = &x
		} else {
			n = &y
		}
		*n = 9
		fmt.Println(x, y)

		nums := []int{1, 2, 3}
		bumpTail(nums)
		fmt.Println(nums, sumHead(nums, 2))

		fmt.Println(early(rs, true), early(rs, false))
		deferred(&p, &q)
		fmt.Println(panics(rs))
		fmt.Println("drops", drops.Load())
	}
}
