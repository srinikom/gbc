package main

// Self-referential slice fields (M68 T9,
// docs/design/0052-owning-struct-fields.md decision 7): shapes that keep
// the field a slice, rejected on the checked output (the self-borrow at
// the store). Each case uses its own struct type.

import "fmt"

// The header kept beyond the expression: Go's x still sees the old
// bytes after fill moves out; an offset pair would not be a value.
type Keep struct {
	out    []byte
	outbuf [8]byte
}

func (k *Keep) fill(n int) { k.out = k.outbuf[:n] } // CANNOT "cannot store a value borrowing from parameter k behind parameter k"
func (k *Keep) take() []byte {
	x := k.out
	k.fill(2)
	return x
}

// A store from another value's array.
type Other struct {
	out    []byte
	outbuf [8]byte
}

func (o *Other) fill(p *Other, n int) { o.out = p.outbuf[:n] } // CANNOT "cannot store a value borrowing from parameter p behind parameter o"

// A copy of the struct: Go's copy still points into the original.
type Copied struct {
	out    []byte
	outbuf [8]byte
}

func (c *Copied) fill(n int) { c.out = c.outbuf[:n] } // CANNOT "cannot store a value borrowing from parameter c behind parameter c"
func dup(c *Copied) Copied   { return *c }

// A re-slice with a high bound: Go allows it up to the capacity.
type High struct {
	out    []byte
	outbuf [8]byte
}

func (h *High) fill(n int) { h.out = h.outbuf[:n] } // CANNOT "cannot store a value borrowing from parameter h behind parameter h"
func (h *High) grow()      { h.out = h.out[:4] }

// Aliasing through the rewrite: the offsets are rewritten (every use is
// an argument, a range or a store), and the view of the array they
// stand for borrows the struct, so a call writing the struct while the
// view is passed or ranged over is the checker's error.
type Alias struct {
	out    []byte
	outbuf [8]byte
}

func (a *Alias) fill(n int) { a.out = a.outbuf[:n] }
func (a *Alias) put(p []byte) int {
	a.outbuf[0] = 9
	return int(p[0])
}
func (a *Alias) sum() int {
	s := 0
	for _, c := range a.out {
		a.fill(1) // CANNOT "cannot borrow *a as mutable because it is also borrowed as shared"
		s += int(c)
	}
	return s
}

func main() {
	k := &Keep{}
	k.fill(3)
	o := &Other{}
	p := &Other{}
	o.fill(p, 2)
	c := &Copied{}
	c.fill(1)
	h := &High{}
	h.fill(1)
	h.grow()
	fmt.Println(len(k.take()), len(o.out), len(dup(c).out), len(h.out))
	a := &Alias{}
	a.fill(2)
	fmt.Println(a.put(a.out), a.sum()) // CANNOT "cannot borrow *a as mutable because it is also borrowed as shared"
}
