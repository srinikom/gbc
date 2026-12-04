//go:build gbc

package main

// Struct embedding (M19): type errors.

type A struct{ X int }
type B struct{ X int }

func (a ref[A]) M() int { return a.X }
func (b ref[B]) M() int { return b.X }

type Both struct {
	A
	B
}

type I interface{ Get() int }

type BadBox struct {
	*I // ERROR unsupported "pointer to interface type I is not supported"
}

type Dup struct {
	A
	A int // ERROR type "duplicate field A"
}

type S struct{ s string }

func (s S) Show() string { return s.s }

type WrapS struct{ S }

type Shower interface{ Show() string }

type C struct{ n int }

func (c mut[C]) Inc() { c.n++ }

type WrapC struct{ C }

type Incer interface{ Inc() }

type Mutating interface{ Get(mut) int }

type WrapM struct{ Mutating }

// a method declared on a named interface type is an error, and is not
// promoted through an embedding (FuzzCompile crash, 2026-11-21)
type Named interface{ Named() }

type NI Named

func (n mut[NI]) Inc() {} // ERROR type "invalid receiver type NI (methods cannot be declared on interface types)"

type WrapNI struct{ NI }

func promotedFromIface() {
	var x Incer = WrapNI{} // ERROR type "WrapNI does not implement Incer (missing method Inc)"
	_ = x
}

func main() {
	var b Both
	_ = b.X   // ERROR type "ambiguous selector b.X"
	_ = b.M() // ERROR type "ambiguous selector b.M"
	_ = b.A.X
	var s Shower = &WrapS{S{"x"}} // ERROR type "method Show takes its receiver of non-copyable type S by value"
	var i Incer = &WrapC{}        // ERROR type "method Inc has receiver mut[C] but Incer declares it shared"
	var g I = &WrapM{}            // ERROR type "method Get is mutating in Mutating but shared in I"
	_, _, _ = s, i, g
}
