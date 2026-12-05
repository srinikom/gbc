package main

// Iterators yielding borrows (M58 T7,
// docs/design/0048-func-type-directives.md decision 6): Values borrows
// its slice for as long as the iterator is used, and each yielded
// pointer is a shared borrow for one loop iteration. The source cannot
// be written or reassigned while the iterator lives, nor written through
// a yielded shared borrow, and two iterators over one slice cannot both
// be mutable (Edit, //gbc:param s=mutview) or mix mutable and shared.
// Keeping a yielded borrow past its iteration or the iterator past its
// source: iter_borrows_kept.go. Accepted uses:
// testdata/run/iter_borrows.go.

import (
	"fmt"
	"iter"
)

type Item struct {
	Name string
	Qty  int
}

//gbc:result borrows(s)
func Values(s []Item) iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		for i := range s {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

// the source written inside the loop
func mutateInLoop(xs []Item) {
	for p := range Values(xs) { // ERROR borrow "cannot borrow xs as mutable because it is also borrowed as shared"
		xs[0].Qty = 9
		fmt.Println(p.Qty)
	}
}

// the source written while an iterator over it is live
func mutateWhileLive(xs []Item) {
	it := Values(xs)
	xs[0].Qty = 9 // ERROR borrow "cannot assign to xs[_].Qty because it is borrowed"
	for p := range it {
		fmt.Println(p.Qty)
	}
}

// the source reassigned (grown) while an iterator over it is live
func reassignWhileLive(xs []Item) {
	it := Values(xs)
	xs = append(xs, Item{}) // ERROR borrow "cannot assign to xs because it is borrowed"
	for p := range it {
		fmt.Println(p.Qty)
	}
	fmt.Println(len(xs))
}

// a write through a yielded shared borrow
func writeShared(xs []Item) {
	for p := range Values(xs) {
		p.Qty++ // ERROR mutability "cannot assign to p.Qty, which is behind a shared reference"
	}
}

//gbc:param s=mutview
//gbc:result borrows(s)
func Edit(s []Item) iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		for i := range s {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

// two mutable iterators over one slice: aliasing mut borrows
func nestedEdit(xs []Item) {
	for a := range Edit(xs) { // ERROR borrow "cannot borrow xs as mutable more than once at a time"
		for b := range Edit(xs) {
			a.Qty += b.Qty
		}
	}
}

// a shared iterator inside a mutable one over the same slice
func editRead(xs []Item) {
	for a := range Edit(xs) { // ERROR borrow "cannot borrow xs as shared because it is also borrowed as mutable"
		for b := range Values(xs) {
			a.Qty += b.Qty
		}
	}
}

func main() {}
