package main

// The swap idiom p, q = q, p (docs/design/0030-generic-stdlib.md
// decision 1) exchanges two places of one type in place, for any type:
// nothing is moved out, cloned or destroyed. Destructor counters check it
// for a type with Drop. The Go twin is at the end of the file.

import (
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct {
	name string
	id   int
}

func (r mut[Res]) Drop() { drops.Add(1) }

type Pair struct {
	a, b Res
	tags []string
}

type Node struct {
	label string
	next  *Node
}

// reverse swaps the elements of a mutview of any element type.
func reverse[T any](xs mutview[T]) {
	for i, j := 0, len(xs)-1; i < j; i, j = i+1, j-1 {
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// exchange swaps through two mut references of an unconstrained T.
func exchange[T any](p, q mut[T]) {
	*p, *q = *q, *p
}

// swapFields swaps fields reached through a mut reference.
func swapFields(p mut[Pair]) {
	p.a, p.b = p.b, p.a
	p.tags[0], p.tags[1] = p.tags[1], p.tags[0]
}

func names(rs view[Res]) string {
	out := ""
	for i := range rs {
		out += fmt.Sprint(rs[i].name, rs[i].id, " ")
	}
	return out
}

func main() {
	// owned strings and slices in variables
	s, t := "left", "right"
	s, t = t, s
	xs, ys := []int{1, 2}, []int{3}
	xs, ys = ys, xs
	fmt.Println(s, t, xs, ys)

	// boxes and their targets
	b1, b2 := &Node{label: "one"}, &Node{label: "two"}
	b1, b2 = b2, b1
	*b1, *b2 = *b2, *b1
	b1.next = &Node{label: "tail"}
	b1.next, b2.next = b2.next, b1.next
	fmt.Println(b1.label, b2.label, b1.next == nil, b2.next.label)

	// values with destructors: nothing is dropped by swapping
	r1, r2 := Res{"a", 1}, Res{"b", 2}
	r1, r2 = r2, r1
	fmt.Println(r1.name, r2.name, "drops:", drops.Load())

	// fields through a mut reference
	p := Pair{a: Res{"x", 1}, b: Res{"y", 2}, tags: []string{"t0", "t1"}}
	swapFields(mut(p))
	fmt.Println(p.a.name, p.b.name, p.tags, "drops:", drops.Load())

	// slice, array and mutview elements; i == j is a no-op
	rs := []Res{{"p", 1}, {"q", 2}, {"r", 3}}
	rs[0], rs[2] = rs[2], rs[0]
	i, j := 1, 1
	rs[i], rs[j] = rs[j], rs[i]
	fmt.Println(names(rs[:]), "drops:", drops.Load())
	arr := [3]string{"u", "v", "w"}
	arr[0], arr[1] = arr[1], arr[0]
	fmt.Println(arr)
	reverse(mut(rs[:]))
	fmt.Println(names(rs[:]), "drops:", drops.Load())
	words := []string{"g", "b", "c"}
	reverse(mut(words[1:]))
	fmt.Println(words)
	// computed indices: one bubble pass
	for k := 0; k+1 < len(rs); k++ {
		rs[k], rs[k+1] = rs[k+1], rs[k]
	}
	fmt.Println(names(rs[:]), "drops:", drops.Load())

	// generic code over an unconstrained T, through mut references
	exchange(mut(r1), mut(r2))
	w0, w1 := "first", "second"
	exchange(mut(w0), mut(w1))
	fmt.Println(r1.name, r2.name, w0, w1, "drops:", drops.Load())

	// Copy types swap as in Go
	n, m := 1, 2
	n, m = m, n
	fmt.Println(n, m)
}

// Go twin (same output; Go has no Drop, so the counter stays 0 there too):
//
//	package main
//
//	import (
//		"fmt"
//		"sync/atomic"
//	)
//
//	var drops atomic.Int64
//
//	type Res struct {
//		name string
//		id   int
//	}
//
//	type Pair struct {
//		a, b Res
//		tags []string
//	}
//
//	type Node struct {
//		label string
//		next  *Node
//	}
//
//	func reverse[T any](xs []T) {
//		for i, j := 0, len(xs)-1; i < j; i, j = i+1, j-1 {
//			xs[i], xs[j] = xs[j], xs[i]
//		}
//	}
//
//	func exchange[T any](p, q *T) {
//		*p, *q = *q, *p
//	}
//
//	func swapFields(p *Pair) {
//		p.a, p.b = p.b, p.a
//		p.tags[0], p.tags[1] = p.tags[1], p.tags[0]
//	}
//
//	func names(rs []Res) string {
//		out := ""
//		for i := range rs {
//			out += fmt.Sprint(rs[i].name, rs[i].id, " ")
//		}
//		return out
//	}
//
//	func main() {
//		s, t := "left", "right"
//		s, t = t, s
//		xs, ys := []int{1, 2}, []int{3}
//		xs, ys = ys, xs
//		fmt.Println(s, t, xs, ys)
//		b1, b2 := &Node{label: "one"}, &Node{label: "two"}
//		b1, b2 = b2, b1
//		*b1, *b2 = *b2, *b1
//		b1.next = &Node{label: "tail"}
//		b1.next, b2.next = b2.next, b1.next
//		fmt.Println(b1.label, b2.label, b1.next == nil, b2.next.label)
//		r1, r2 := Res{"a", 1}, Res{"b", 2}
//		r1, r2 = r2, r1
//		fmt.Println(r1.name, r2.name, "drops:", drops.Load())
//		p := Pair{a: Res{"x", 1}, b: Res{"y", 2}, tags: []string{"t0", "t1"}}
//		swapFields(&p)
//		fmt.Println(p.a.name, p.b.name, p.tags, "drops:", drops.Load())
//		rs := []Res{{"p", 1}, {"q", 2}, {"r", 3}}
//		rs[0], rs[2] = rs[2], rs[0]
//		i, j := 1, 1
//		rs[i], rs[j] = rs[j], rs[i]
//		fmt.Println(names(rs), "drops:", drops.Load())
//		arr := [3]string{"u", "v", "w"}
//		arr[0], arr[1] = arr[1], arr[0]
//		fmt.Println(arr)
//		reverse(rs)
//		fmt.Println(names(rs), "drops:", drops.Load())
//		words := []string{"g", "b", "c"}
//		reverse(words[1:])
//		fmt.Println(words)
//		for k := 0; k+1 < len(rs); k++ {
//			rs[k], rs[k+1] = rs[k+1], rs[k]
//		}
//		fmt.Println(names(rs), "drops:", drops.Load())
//		exchange(&r1, &r2)
//		w0, w1 := "first", "second"
//		exchange(&w0, &w1)
//		fmt.Println(r1.name, r2.name, w0, w1, "drops:", drops.Load())
//		n, m := 1, 2
//		n, m = m, n
//		fmt.Println(n, m)
//	}
