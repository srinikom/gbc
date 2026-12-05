package driver_test

import "testing"

// Differential tests of complex numbers (M69,
// docs/design/0053-complex-numbers.md) against Go.

// complexParts are the real and imaginary parts the arithmetic test
// combines: zeros of both signs, ordinary values, infinities, NaN, and
// magnitudes whose products and quotients overflow or underflow.
const complexParts = `[]float64{0, math.Copysign(0, -1), 1, -1, 0.5, -3, 1e308, -1e308, 1e-308, 5e-324, 1e154, -1e-160, math.Inf(1), math.Inf(-1), math.NaN()}`

// TestComplexDifferentialArith: +, -, *, / (Go's formula and
// runtime.complex128div), unary minus, == and !=, complex/real/imag and
// conversions over every pair of values built from complexParts, each
// part printed bit-exactly (NaNs as NaN: their sign and payload are not
// specified by Go).
func TestComplexDifferentialArith(t *testing.T) {
	src := `package main

import (
	"fmt"
	"math"
	"strings"
)

type C complex128

func bits(f float64) string {
	if f != f {
		return "NaN"
	}
	return fmt.Sprintf("%016x", math.Float64bits(f))
}

func show(c complex128) string { return bits(real(c)) + ":" + bits(imag(c)) }

func main() {
	parts := ` + complexParts + `
	var vals []complex128
	for _, re := range parts {
		for _, im := range parts {
			vals = append(vals, complex(re, im))
		}
	}
	for i, x := range vals {
		fmt.Println(i, show(x), show(-x), show(+x), show(complex128(C(x))))
		var b strings.Builder
		for _, y := range vals {
			b.WriteString(show(x*y))
			b.WriteByte(' ')
			b.WriteString(show(x/y))
			b.WriteByte(' ')
			b.WriteString(show(x+y))
			b.WriteByte(' ')
			b.WriteString(show(x-y))
			if x == y {
				b.WriteString(" =")
			}
			if x != y {
				b.WriteString(" !")
			}
			b.WriteByte('|')
		}
		fmt.Println(b.String())
	}
	// compound assignment, ++ and --, named types, constants folded at
	// compile time against the same operations at run time
	z := complex(1.5, -2.5)
	z *= 3i
	z /= complex(0.25, 4)
	z++
	z -= 1e300i
	z--
	var c C = 2 - 1i
	c = c * c / (c + 1)
	fmt.Println(show(z), show(complex128(c)))
	const k1 = (1.5 - 2.5i) * 3i / (0.25 + 4i)
	x1, x2, x3 := 1.5-2.5i, 3i, 0.25+4i
	fmt.Println(show(k1), show(x1*x2/x3), real(k1) == real(x1*x2/x3))
	const k2 = 1e308i * 10 / 1e10
	fmt.Println(show(k2), show(complex(0, 1e308)*10/1e10))
}
`
	goDiffRun(t, src)
}
