//go:build gbc

package main

// ...mut[any] parameters (docs/design/0076-database-sql.md decision 1
// (A)): the declarations and uses the type checker rejects. The list
// and its elements cannot be stored (a slice, a global, a channel, an
// owning closure), returned, captured by a goroutine or copied out of the
// list; only ...mut[any] is provided; a []any or a shared
// reference is not a list of exclusive borrows. The borrow conflicts are
// in mut_variadic.go.

import "fmt"

func scan(dest ...mut[any]) error { return nil }

func set(v mut[any]) {}

func ints(xs ...mut[int]) {} // ERROR unsupported "cannot be stored in a variadic parameter"

type Shape interface{ Area() float64 }

func shapes(ss ...mut[Shape]) {} // ERROR unsupported "cannot be stored in a variadic parameter"

var global mut[any] // ERROR lifetime "package-level variable global cannot hold a borrow (type mut[any])"

func inSlice(dest ...mut[any]) {
	s := []mut[any]{dest[0]} // ERROR unsupported "cannot be stored in a slice or array"
	_ = s
}

func send(c chan mut[any], dest ...mut[any]) {} // ERROR unsupported "cannot be stored in"

func owning(dest ...mut[any]) *func() int {
	return &func() int { return len(dest) } // ERROR lifetime "owning closure cannot capture dest (type mutview[mut[any]])"
}

func goroutine(dest ...mut[any]) {
	go func() { fmt.Println(len(dest)) }() // ERROR lifetime "owning closure cannot capture dest (type mutview[mut[any]])"
}

func goCall(dest ...mut[any]) {
	go scan(dest...) // ERROR unsupported "go statement: scan is variadic"
}

func ret(dest ...mut[any]) mut[any] { // ERROR lifetime "a function with a ...mut[any] parameter cannot return a reference (mut[any]): the destinations are lent for the call only"
	return dest[0]
}

func retList(dest ...mut[any]) mutview[mut[any]] { // ERROR unsupported "references to references are not supported"
	return dest
}

func rangeValue(dest ...mut[any]) {
	for _, d := range dest { // ERROR move "cannot copy element of non-copyable type mut[any] out of dest"
		set(d)
	}
}

func main() {
	var a int64
	ptrs := []any{1, 2}
	scan(ptrs...) // ERROR type "cannot use ptrs (type []any) as []mut[any] value in argument to scan"
	var r ref[int64] = &a
	scan(r) // ERROR mutability "cannot use shared reference r (type ref[int64]) as mut[any]"
	fmt.Println(a)
}
