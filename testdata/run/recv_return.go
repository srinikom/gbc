// gocompat

// Receiver-returning methods (M73, docs/design/0070-math-big.md
// decision 2): Set, Add, Neg and Double return their receiver, so their
// result borrows it; a temporary receiver (new(Int), &Int{}) is bound to
// the variable first (x := new(Int); x.SetInt64(3)), to a fresh one in
// a return or when the call names the variable (d = new(Int).Neg(d)),
// SetString's borrowed result keeps a hidden variable alive, and one
// passed to a borrowed parameter borrows its temporary for the call.
package main

import (
	"fmt"
	"strconv"
)

type Int struct {
	neg bool
	abs []uint
}

func (z *Int) SetInt64(v int64) *Int {
	z.neg = v < 0
	if v < 0 {
		v = -v
	}
	z.abs = []uint{uint(v)}
	return z
}

func (z *Int) Set(x *Int) *Int {
	z.neg = x.neg
	z.abs = append([]uint(nil), x.abs...)
	return z
}

func (z *Int) Add(x, y *Int) *Int {
	z.abs = []uint{x.abs[0] + y.abs[0]}
	return z
}

func (z *Int) Neg(x *Int) *Int {
	z.Set(x)
	z.neg = !z.neg
	return z
}

// Double returns a receiver-returning call on z.
func (z *Int) Double() *Int {
	return z.Add(z, z)
}

//gbc:result borrows(z)
func (z *Int) SetString(s string) (*Int, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return z, false
	}
	return z.SetInt64(v), true
}

func (z *Int) String() string {
	if z.neg {
		return fmt.Sprint("-", z.abs[0])
	}
	return fmt.Sprint(z.abs[0])
}

func NewInt(v int64) *Int { return new(Int).SetInt64(v) }

func sum(a, b *Int) *Int {
	return new(Int).Add(a, b)
}

type Holder struct{ v *Int }

// show borrows x: a receiver-returning call passed to it is passed as
// the borrow of its temporary receiver, which lives for the call.
func show(name string, x *Int) {
	fmt.Println(name, x)
}

func pick(k int, a, b *Int) *Int {
	switch k {
	case 0:
		return new(Int).Add(a, b)
	}
	return new(Int).Neg(a).Double()
}

func main() {
	a := new(Int).SetInt64(3)
	var b = new(Int).SetInt64(4)
	c := sum(a, b)
	d := NewInt(10)
	d = new(Int).Neg(d)
	e := new(Int).SetInt64(2).Double()
	f := (&Int{}).Set(c)
	f.Add(f, a)
	g, ok := new(Int).SetString("42")
	fmt.Println(a, b, c, d, e, f, g, ok)
	fmt.Println(new(Int).Add(a, b))
	// temporaries in header init statements, bound before the header
	if s := new(Int).Add(a, b); s.String() != "" {
		fmt.Println("if", s)
	}
	switch n := new(Int).Neg(a); n.String() {
	case "-3":
		fmt.Println("switch", n)
	}
	if p, ok := new(Int).SetString("x"); !ok {
		fmt.Println("parse", p.neg, len(p.abs), ok)
	}
	var h Holder
	h.v = new(Int).SetInt64(9)
	var w *Int = new(Int).Set(h.v)
	w.Add(w, w)
	fmt.Println(h.v, w, pick(0, a, b), pick(1, a, b))
	show("arg", new(Int).Add(a, b))
	show("chain", new(Int).Neg(a).Double())
}
