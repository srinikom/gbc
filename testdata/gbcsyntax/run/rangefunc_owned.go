//go:build gbc

package main

// Iterators over owned data (docs/design/0034-iterators.md decisions 1-3):
// a collection lends its elements as iter.Seq[ref[T]] (an iterator
// returned by a method borrows the receiver), the body writes enclosing
// variables, elements with a destructor stay owned by the collection, an
// owning iterator (*func) is stored and called later, an iterator over an
// iterator, and a panic in the body destroys the body's values and the
// iterator's (the function's own values after its deferred calls, as
// GBC destroys locals at exit).

import (
	"fmt"
	"iter"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type List[T any] struct{ head *element[T] }

type element[T any] struct {
	next *element[T]
	val  T
}

func (lst mut[List[T]]) Push(v T) {
	lst.head = &element[T]{next: take(lst.head), val: v}
}

func (lst ref[List[T]]) All() iter.Seq[ref[T]] {
	return func(yield func(ref[T]) bool) {
		for e := &lst.head; *e != nil; e = &(*e).next {
			if !yield(&(*e).val) {
				return
			}
		}
	}
}

func (lst mut[List[T]]) Each() iter.Seq2[int, mut[T]] {
	return func(yield func(int, mut[T]) bool) {
		i := 0
		for e := mut(lst.head); *e != nil; e = mut((*e).next) {
			if !yield(i, mut((*e).val)) {
				return
			}
			i++
		}
	}
}

// an iterator over an iterator: it borrows seq
func evens(seq iter.Seq[int]) iter.Seq[int] {
	return func(yield func(int) bool) {
		for v := range seq {
			if v%2 == 0 && !yield(v) {
				return
			}
		}
	}
}

func upTo(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := range n {
			if !yield(i) {
				return
			}
		}
	}
}

// an owning iterator: it owns its state and can be stored
func countdown(from int) *func(yield func(int) bool) {
	label := fmt.Sprint("countdown ", from)
	return &func(yield func(int) bool) {
		for i := from; i > 0; i-- {
			if !yield(i) {
				break
			}
		}
		fmt.Println(label, "finished")
	}
}

func longest(lst ref[List[string]]) string {
	best := ""
	for s := range lst.All() {
		if len(*s) > len(best) {
			best = clone(*s)
		}
	}
	return best
}

func failing(lst ref[List[Res]]) {
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	tmp := Res{name: "body-local"}
	for r := range lst.All() {
		local := Res{name: "iteration " + r.name}
		if r.name == "b" {
			panic("stop at " + r.name)
		}
		fmt.Println("visit", local.name, tmp.name)
	}
}

func main() {
	var words List[string]
	words.Push("go")
	words.Push("borrow")
	words.Push("own")
	total := 0
	for w := range words.All() {
		total += len(*w)
	}
	fmt.Println("total", total, "longest", longest(&words))
	for i, w := range words.Each() {
		*w = fmt.Sprint(i, ":", *w)
	}
	for w := range words.All() {
		fmt.Println(*w)
	}

	var rs List[Res]
	rs.Push(Res{name: "c"})
	rs.Push(Res{name: "b"})
	rs.Push(Res{name: "a"})
	for r := range rs.All() {
		if r.name == "b" {
			break
		}
		fmt.Println("res", r.name)
	}
	failing(&rs)

	for v := range evens(upTo(7)) {
		fmt.Println("even", v)
	}

	cd := countdown(3)
	for v := range cd {
		fmt.Println("tick", v)
	}
	for v := range cd {
		if v == 2 {
			break
		}
		fmt.Println("again", v)
	}
	fmt.Println("end")
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"iter"
//	)
//
//	type Res struct{ name string }
//
//	type List[T any] struct{ head *element[T] }
//
//	type element[T any] struct {
//		next *element[T]
//		val  T
//	}
//
//	func (lst *List[T]) Push(v T) {
//		lst.head = &element[T]{next: lst.head, val: v}
//	}
//
//	func (lst *List[T]) All() iter.Seq[*T] {
//		return func(yield func(*T) bool) {
//			for e := lst.head; e != nil; e = e.next {
//				if !yield(&e.val) {
//					return
//				}
//			}
//		}
//	}
//
//	func (lst *List[T]) Each() iter.Seq2[int, *T] {
//		return func(yield func(int, *T) bool) {
//			i := 0
//			for e := lst.head; e != nil; e = e.next {
//				if !yield(i, &e.val) {
//					return
//				}
//				i++
//			}
//		}
//	}
//
//	func evens(seq iter.Seq[int]) iter.Seq[int] {
//		return func(yield func(int) bool) {
//			for v := range seq {
//				if v%2 == 0 && !yield(v) {
//					return
//				}
//			}
//		}
//	}
//
//	func upTo(n int) iter.Seq[int] {
//		return func(yield func(int) bool) {
//			for i := range n {
//				if !yield(i) {
//					return
//				}
//			}
//		}
//	}
//
//	func countdown(from int) func(yield func(int) bool) {
//		label := fmt.Sprint("countdown ", from)
//		return func(yield func(int) bool) {
//			for i := from; i > 0; i-- {
//				if !yield(i) {
//					break
//				}
//			}
//			fmt.Println(label, "finished")
//		}
//	}
//
//	func longest(lst *List[string]) string {
//		best := ""
//		for s := range lst.All() {
//			if len(*s) > len(best) {
//				best = *s
//			}
//		}
//		return best
//	}
//
//	func failing(lst *List[Res]) {
//		tmp := Res{name: "body-local"}
//		defer fmt.Println("drop", tmp.name)
//		defer func() {
//			fmt.Println("recovered:", recover())
//		}()
//		for r := range lst.All() {
//			local := Res{name: "iteration " + r.name}
//			if r.name == "b" {
//				fmt.Println("drop", local.name)
//				panic("stop at " + r.name)
//			}
//			fmt.Println("visit", local.name, tmp.name)
//			fmt.Println("drop", local.name)
//		}
//	}
//
//	func main() {
//		var words List[string]
//		words.Push("go")
//		words.Push("borrow")
//		words.Push("own")
//		total := 0
//		for w := range words.All() {
//			total += len(*w)
//		}
//		fmt.Println("total", total, "longest", longest(&words))
//		for i, w := range words.Each() {
//			*w = fmt.Sprint(i, ":", *w)
//		}
//		for w := range words.All() {
//			fmt.Println(*w)
//		}
//
//		var rs List[Res]
//		rs.Push(Res{name: "c"})
//		rs.Push(Res{name: "b"})
//		rs.Push(Res{name: "a"})
//		for r := range rs.All() {
//			if r.name == "b" {
//				break
//			}
//			fmt.Println("res", r.name)
//		}
//		failing(&rs)
//
//		for v := range evens(upTo(7)) {
//			fmt.Println("even", v)
//		}
//
//		cd := countdown(3)
//		for v := range cd {
//			fmt.Println("tick", v)
//		}
//		for v := range cd {
//			if v == 2 {
//				break
//			}
//			fmt.Println("again", v)
//		}
//		fmt.Println("end")
//		fmt.Println("drop c")
//		fmt.Println("drop b")
//		fmt.Println("drop a")
//	}
