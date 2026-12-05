//go:build gbc

package main

// Borrow conversions ref[T](r) and mut[T](r)
// (docs/design/0044-consuming-receivers.md decision 6): only same-kind
// references to types with identical underlying types convert, and a
// shared one never becomes mutable.

import "fmt"

type P struct{ Age int }

type byAge []P

func (s ref[byAge]) Len() int      { return len(s) }
func (s mut[byAge]) Swap(i, j int) { s[i], s[j] = s[j], s[i] }

type Shower interface{ Len() int }

type View[a lifetime] struct{ xs view[int, a] }

type View2[a lifetime] struct{ xs view[int, a] }

func sharedToMut(people []P) {
	r := mut[byAge](&people) // ERROR type "a shared reference does not convert to a mutable one"
	r.Swap(0, 1)
}


func differentUnder(xs []int) {
	r := ref[byAge](&xs) // ERROR type "[]int and byAge have different underlying types"
	fmt.Println(r.Len())
}

func valueOperand(people []P) {
	r := ref[byAge](people) // ERROR type "only a reference converts to a reference type"
	fmt.Println(r.Len())
}

func ifaceSource(people byAge) {
	r := ref[Shower](&people) // a borrowed-interface coercion, not a borrow conversion
	fmt.Println(r.Len())
	q := ref[byAge](r) // ERROR type "borrow conversions apply to types that are not interfaces, type parameters or borrowing types"
	fmt.Println(q.Len())
}

func borrowingType(v ref[View]) {
	w := ref[View2](v) // ERROR type "borrow conversions apply to types that are not interfaces, type parameters or borrowing types"
	fmt.Println(len(w.xs))
}

func generic[T any](x ref[T]) {
	y := ref[T](x) // ERROR type "borrow conversions apply to types that are not interfaces, type parameters or borrowing types"
	_ = y
}

func main() {}
