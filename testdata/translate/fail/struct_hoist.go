package main

// Owning stores into borrowing fields that are not hoisted (M68 T3,
// docs/design/0052-owning-struct-fields.md decision 4a): only a
// construction kept in a local used through fields, methods and
// arguments is. A struct returned, a local copied or returned, or an
// owned value after a call in the literal keeps the rejection (until
// maybe-owned fields, T5). Each case uses its own struct type.

import "fmt"

// Returned: the struct escapes its function.
type Ret struct{ buf []byte }

func newRet(n int) *Ret { return &Ret{buf: make([]byte, n)} }

func retView(b []byte) int {
	r := Ret{buf: b[1:]} // CANNOT "Ret.buf both owns and borrows its slice"
	return len(r.buf)
}

// A local that is copied.
type Cp struct{ buf []byte }

func copied(b []byte) int {
	c := Cp{buf: make([]byte, 2)}
	d := c
	e := Cp{buf: b[1:]} // CANNOT "Cp.buf both owns and borrows its slice"
	return len(d.buf) + len(e.buf)
}

// An element before the owned value calls a function: hoisting would
// evaluate the owned value first.
type Ord struct {
	n   int
	buf []byte
}

func size() int { return 2 }

func ordered(b []byte) int {
	o := Ord{n: size(), buf: make([]byte, 2)}
	p := Ord{n: 1, buf: b[1:]} // CANNOT "Ord.buf both owns and borrows its slice"
	return o.n + len(o.buf) + p.n
}

// Declared from another struct type that is converted to: S cannot be
// given T's field list.
type base struct{ buf []byte }

type Conv base // CANNOT "Conv stores borrowed data but is declared from another type (type Conv base)"

func converted(b []byte) int {
	c := Conv{buf: b[1:]}
	return len(base(c).buf)
}

func main() {
	b := []byte{1, 2, 3}
	fmt.Println(len(newRet(2).buf), retView(b), copied(b), ordered(b), converted(b))
}
