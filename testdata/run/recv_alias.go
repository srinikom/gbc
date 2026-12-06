// gocompat

// Arguments that are the receiver (M73, docs/design/0070-math-big.md
// decision 1): in z.Add(z, x) GBC would lend z mutably and shared at
// once, so the translator passes a copy of z (gbcAliasN :=
// clone(*z) before the statement). The methods below write their
// receiver while they read their arguments, in ways that give the same
// result when the receiver is an argument, as math/big's methods do;
// the copies keep Go's results.
package main

import "fmt"

type nat []uint

func (z nat) make(n int) nat {
	if n <= cap(z) {
		return z[:n]
	}
	return make(nat, n, n+4)
}

// add sets z = x + y elementwise, reusing z's storage.
//
//gbc:recv own
func (z nat) add(x, y nat) nat {
	n := max(len(x), len(y))
	z = z.make(n)
	for i := 0; i < n; i++ {
		var a, b uint
		if i < len(x) {
			a = x[i]
		}
		if i < len(y) {
			b = y[i]
		}
		z[i] = a + b
	}
	return z
}

type Int struct {
	neg bool
	abs nat
}

func NewInt(v uint) *Int {
	return &Int{abs: nat{v}}
}

func (z *Int) Add(x, y *Int) {
	//gbc:take
	z.abs = z.abs.add(x.abs, y.abs)
}

// Mul multiplies elementwise into a fresh slice.
func (z *Int) Mul(x, y *Int) {
	n := min(len(x.abs), len(y.abs))
	r := make(nat, n)
	for i := 0; i < n; i++ {
		r[i] = x.abs[i] * y.abs[i]
	}
	z.abs = r
}

// Shift sets z to x shifted by one element. Like math/big's methods it
// gives the same result when z and x are one value (it reads x before
// it replaces z.abs).
func (z *Int) Shift(x *Int) {
	r := make(nat, len(x.abs)+1)
	copy(r[1:], x.abs)
	z.abs = r
}

// AddAbs adds a nat to z.
func (z *Int) AddAbs(x nat) {
	//gbc:take
	z.abs = z.abs.add(x, nil)
}

func (z *Int) Sign() int {
	if len(z.abs) == 0 {
		return 0
	}
	return 1
}

func (z *Int) Len() int { return len(z.abs) }

// AddN sets z = x + x and returns z's length.
func (z *Int) AddN(x *Int) int {
	z.Add(x, x)
	return len(z.abs)
}

type Pair struct{ a, b Int }

func double(z *Int) {
	z.Add(z, z) // one copy, passed twice
}

func addTo(z *Int, x *Int) int {
	if z.Add(z, x); z.Sign() > 0 { // an if's init statement
		return len(z.abs)
	}
	return 0
}

func twice(z *Int) int {
	return z.AddN(z) // a return statement
}

func grow(z *Int) int {
	switch z.Shift(z); z.Len() {
	case 2:
		return 2
	}
	return z.Len()
}

func main() {
	z := NewInt(3)
	x := NewInt(4)
	z.Add(z, x)
	fmt.Println("add", z.abs)
	z.Mul(z, z)
	fmt.Println("mul", z.abs)
	double(z)
	fmt.Println("double", z.abs)
	z.Shift(z)
	fmt.Println("shift", z.abs)

	// a field path: p.a is both the receiver and the first argument
	p := &Pair{a: Int{abs: nat{1, 2}}, b: Int{abs: nat{10, 20}}}
	p.a.Add(&p.a, &p.b)
	fmt.Println("pair", p.a.abs)

	// a consumed slice receiver that is also an argument
	var s nat
	s = s.add(nat{1, 1}, nat{2})
	s = s.add(s, s)
	fmt.Println("nat", s)

	// an overlapping path: z.abs is part of the receiver z
	z.AddAbs(z.abs)
	fmt.Println("overlap", z.abs)

	// a call with only constant arguments may run before the copy
	z.Add(z, NewInt(5))
	fmt.Println("const arg", z.abs, addTo(z, x), grow(z))
	fmt.Println("return", twice(x), x.abs)
}
