//go:build gbc

package main

// ...mut[any] parameters (docs/design/0076-database-sql.md decision 1
// (A)): each argument is its own exclusive borrow, so overlapping
// arguments conflict (the same variable twice, a variable and its
// field, two elements of one slice); inside the callee an element is
// reborrowed for one use at a time, never moved out (into a borrowing
// struct) or replaced, and the list moves like a mutable view. The type checker's
// rejections are in mut_variadic_types.go.

import "fmt"

type S struct{ A int64 }

type Holder[a lifetime] struct{ d mut[any, a] }

func scan(dest ...mut[any]) error { return nil }

func set(v mut[any]) {}

func field(dest ...mut[any]) {
	h := Holder{d: dest[0]} // ERROR move "cannot move out of dest[_], which is behind a view"
	_ = h
}

func reborrow(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case int64:
		set(dest[0]) // ERROR borrow "cannot borrow *dest[_] as mutable more than once at a time"
		*d = 1
	}
}

func moveList(dest ...mut[any]) {
	x := dest
	scan(dest...) // ERROR move "use of moved value: dest"
	scan(x...)
}

func assign(dest ...mut[any]) {
	var y int64
	dest[0] = mut(y) // ERROR mutability "cannot assign to dest[_]: the elements of a ...mut[any] list are the caller's borrows, lent for the call"
}

// forward lends the list to assign, then would replace an element:
// had assign replaced dest[0] with a borrow of its local, the caller's
// later use would read a dead variable
func forward(dest ...mut[any]) {
	assign(dest...)
	dest[1] = dest[0] // ERROR mutability "cannot assign to dest[_]: the elements of a ...mut[any] list" // ERROR move "cannot move out of dest[_], which is behind a view"
}

func main() {
	var a, b int64
	var s S
	xs := []int64{1, 2}
	scan(mut(a), mut(a))         // ERROR borrow "cannot borrow a as mutable more than once at a time"
	scan(mut(s), mut(s.A))       // ERROR borrow "cannot borrow s.A as mutable more than once at a time"
	scan(mut(xs[0]), mut(xs[1])) // ERROR borrow "cannot borrow xs[_] as mutable more than once at a time"
	scan(mut(a), mut(b))         // ok: distinct places
	fmt.Println(a, b)
}
