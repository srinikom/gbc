package main

// Value receivers on a named slice type are borrowed: ref[T], or mut[T]
// when the method writes elements (run/slice_value_receivers.go). Go
// copies the slice header, so returning or appending to the receiver
// is a move out of the borrow in GBC, and an element write through the
// receiver conflicts with a live borrow of an element.

import "fmt"

type ints []int

func (s ints) Self() ints { return s } // ERROR move "cannot move out of *s, which is behind a reference"

func (s ints) Push(x int) ints { return append(s, x) } // ERROR move "cannot move out of *s, which is behind a reference"

func (s ints) Set(i, x int) { s[i] = x }

func main() {
	a := ints{1, 2, 3}
	first := &a[0]
	a.Set(0, 9) // ERROR borrow "cannot borrow a as mutable because it is also borrowed as shared"
	fmt.Println(*first, a.Self(), a.Push(4))
}
