// gocompat

// math/big (M73): digits of constants with big.Float — e from its
// series at 400 bits, sqrt(2) and the golden ratio at 1000 bits, pi by
// Machin's formula, and Text in several formats.
package main

import (
	"fmt"
	"math/big"
)

const prec = 1000

func newF() *big.Float { return new(big.Float).SetPrec(prec) }

// arctanInv returns atan(1/x) = 1/x - 1/(3x^3) + 1/(5x^5) - ...
func arctanInv(x int64) *big.Float {
	sum := newF()
	xx := newF().SetInt64(x * x)
	term := newF().SetInt64(1)
	term.Quo(term, newF().SetInt64(x)) // 1/x
	eps := newF().SetMantExp(newF().SetInt64(1), -prec)
	for k := int64(0); ; k++ {
		t := newF().Quo(term, newF().SetInt64(2*k+1))
		if k%2 == 0 {
			sum.Add(sum, t)
		} else {
			sum.Sub(sum, t)
		}
		term.Quo(term, xx)
		if term.Cmp(eps) < 0 {
			break
		}
	}
	return sum
}

func main() {
	e := new(big.Float).SetPrec(400).SetInt64(1)
	term := new(big.Float).SetPrec(400).SetInt64(1)
	for i := int64(1); i < 120; i++ {
		term.Quo(term, new(big.Float).SetInt64(i))
		e.Add(e, term)
	}
	fmt.Println("e ", e.Text('f', 100))

	two := newF().SetInt64(2)
	s2 := newF().Sqrt(two)
	fmt.Println("s2", s2.Text('f', 120))
	five := newF().SetInt64(5)
	phi := newF().Sqrt(five)
	phi.Add(phi, newF().SetInt64(1))
	phi.Quo(phi, two)
	fmt.Println("phi", phi.Text('g', 80))

	// pi = 16 atan(1/5) - 4 atan(1/239)
	a := arctanInv(5)
	a.Mul(a, newF().SetInt64(16))
	b := arctanInv(239)
	b.Mul(b, newF().SetInt64(4))
	pi := newF().Sub(a, b)
	fmt.Println("pi", pi.Text('f', 150))
	f64, acc := pi.Float64()
	fmt.Println(f64, acc, pi.Text('e', 30), pi.Text('x', 20), pi.MinPrec() > 900)
}
