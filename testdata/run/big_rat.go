// gocompat

// math/big (M73): Rat arithmetic — the harmonic numbers H(1..20), a
// continued fraction for sqrt(2), SetString of decimals and fractions,
// FloatString and Float64.
package main

import (
	"fmt"
	"math/big"
)

func harmonic(n int64) *big.Rat {
	h := new(big.Rat)
	for i := int64(1); i <= n; i++ {
		h.Add(h, big.NewRat(1, i))
	}
	return h
}

func main() {
	for _, n := range []int64{1, 2, 10, 20} {
		h := harmonic(n)
		f, exact := h.Float64()
		fmt.Println(n, h, h.FloatString(12), f, exact)
	}
	// sqrt(2) = 1 + 1/(2 + 1/(2 + ...))
	x := big.NewRat(1, 1)
	one := big.NewRat(1, 1)
	for i := 0; i < 20; i++ {
		x.Add(x, one)
		x.Inv(x)
		x.Add(x, one)
	}
	fmt.Println(x, x.FloatString(20))
	for _, s := range []string{"3/4", "1.25", "-2.5e-3", "bad"} {
		r, ok := new(big.Rat).SetString(s)
		if ok {
			fmt.Println(s, r, r.IsInt())
		} else {
			fmt.Println(s, "invalid")
		}
	}
	a, b := big.NewRat(2, 3), big.NewRat(-5, 7)
	fmt.Println(new(big.Rat).Mul(a, b), new(big.Rat).Quo(a, b), a.Cmp(b))
	fmt.Println(new(big.Rat).Sub(a, b).Num(), new(big.Rat).Abs(b))
}
