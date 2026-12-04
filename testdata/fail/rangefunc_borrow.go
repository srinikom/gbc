package main

// Range over functions and the borrow checker (docs/design/0034-
// iterators.md): the loop body is a borrowing closure that lives for the
// iterator call, so it cannot mutate what the iterator borrows; yield
// cannot outlive the iterator call; a returned iterator borrows only what
// its function borrows. (A conflict in the body is reported at the range
// statement, where the body's closure is created.)

import (
	"fmt"
	"iter"
)

type List struct{ items []int }

func (lst *List) Push(v int) { lst.items = append(lst.items, v) }

func (lst *List) All() iter.Seq[int] {
	return func(yield func(int) bool) {
		for _, v := range lst.items {
			if !yield(v) {
				return
			}
		}
	}
}

func mutate() {
	var lst List
	lst.Push(1)
	for v := range lst.All() { // ERROR borrow "cannot borrow lst as mutable because it is also borrowed as shared"
		lst.Push(v)
	}
}

func store() {
	saved := func(int) bool { return true }
	seq := func(yield func(int) bool) { saved = yield } // ERROR lifetime "cannot store a value borrowing from parameter yield behind captured variable saved"
	for x := range seq {
		fmt.Println(x)
	}
	saved(1)
}

//gbc:param xs=own
func leak(xs []int) iter.Seq[int] {
	return func(yield func(int) bool) { // ERROR lifetime "cannot return a reference to xs: parameter xs is owned by this function and destroyed when it returns"
		for _, x := range xs {
			if !yield(x) {
				return
			}
		}
	}
}

func leakLocal() iter.Seq[int] {
	s := "local"
	return func(yield func(int) bool) { // ERROR lifetime "cannot return a reference to local variable s"
		yield(len(s))
	}
}

func moveOuter() {
	s := "outer"
	for range one {
		//gbc:move
		t := s // ERROR move "cannot move captured variable s out of a borrowing closure"
		fmt.Println(t)
	}
}

func one(yield func(int) bool) {}

func main() {}
