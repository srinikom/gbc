//go:build gbc

package main

// Nil-able references (docs/design/0058-nilable-receivers.md decision
// 1): where they may be written, what they may refer to, what converts
// to them and what they compare with.

type C struct{ n int }

type S struct {
	r ref[C, nil] // ERROR type "a nil-able reference can only be the type of a receiver, a parameter or a local variable"
}

func result() ref[C, nil] { // ERROR type "a nil-able reference can only be the type of a receiver, a parameter or a local variable"
	return nil
}

func elems(xs []ref[C, nil]) {} // ERROR type "a nil-able reference can only be the type of a receiver, a parameter or a local variable"

func number(p ref[int, nil]) {} // ERROR type "a nil-able reference must refer to a struct type"

func aView(p view[C, nil]) {} // ERROR type "only ref and mut references can be nil-able"

func compare(c ref[C, nil], d ref[C]) bool {
	return c == d // ERROR type "mismatched types ref[C, nil] and ref[C]"
}

func mutFromRef(c ref[C]) {
	var m mut[C, nil] = c // ERROR type "cannot use c (type ref[C]) as type mut[C, nil]"
	_ = m
}

func main() {}
