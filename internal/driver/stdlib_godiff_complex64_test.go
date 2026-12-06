package driver_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// Differential tests of complex64 (M88 T5, docs/design/0056-float32.md
// decision 6) against Go.

// complex64Parts are the real and imaginary parts the arithmetic test
// combines: zeros of both signs, ordinary values, float32 extremes whose
// products and quotients overflow or underflow in float32 but not in the
// float64 Go computes them in, infinities and NaN.
const complex64Parts = `[]float32{0, float32(math.Copysign(0, -1)), 1, -1, 0.1, -3, 3e38, -3e38, 1e-38, 1e-45, 2e19, -1e-20,
		float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())}`

// TestComplex64DifferentialArith: +, -, * (Go's formula in float64,
// narrowed), / (complex128div of the widened operands, narrowed), unary
// minus, == and !=, conversions to and from complex128 over every pair
// of values built from complex64Parts, each part printed bit-exactly
// (NaNs as NaN), and constant folding against run-time results.
func TestComplex64DifferentialArith(t *testing.T) {
	src := `package main

import (
	"fmt"
	"math"
	"strings"
)

type C complex64

func bits(f float32) string {
	if f != f {
		return "NaN"
	}
	return fmt.Sprintf("%08x", math.Float32bits(f))
}

func show(c complex64) string { return bits(real(c)) + ":" + bits(imag(c)) }

func main() {
	parts := ` + complex64Parts + `
	var vals []complex64
	for _, re := range parts {
		for _, im := range parts {
			vals = append(vals, complex(re, im))
		}
	}
	for i, x := range vals {
		w := complex128(x)
		fmt.Println(i, show(x), show(-x), show(complex64(C(x))), show(complex64(w*w)), show(complex64(w)))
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
	z := complex(float32(1.5), -2.5)
	z *= 3i
	z /= complex(0.25, 4)
	z++
	z -= 1e30i
	z--
	var c C = 2 - 1i
	c = c * c / (c + 1)
	fmt.Println(show(z), show(complex64(c)))
	const k1 complex64 = (0.1 - 2.5i) * 3i / (0.25 + 4i)
	const k2 = complex64(0.1) * complex64(0.1i)
	x1, x2, x3 := complex64(0.1-2.5i), complex64(3i), complex64(0.25+4i)
	fmt.Println(show(k1), show(x1*x2/x3), show(k2), show(complex64(0.1)*complex64(0.1i)))
}
`
	goDiffRun(t, src)
}

// TestComplex64DifferentialFmt: fmt's formatting of complex64 values
// (float32 parts, shortest digits read back as float32) with every
// directive of the complex128 test, static and run-time formats.
func TestComplex64DifferentialFmt(t *testing.T) {
	var static, formats strings.Builder
	for _, f := range complexFormats() {
		fmt.Fprintf(&formats, "\t%s,\n", strconv.Quote(f))
		fmt.Fprintf(&static, "\tfmt.Printf(%s, a, b, c, d, e, g, h, k)\n", strconv.Quote(strings.Repeat(f+"|", 8)+"\n"))
	}
	src := `package main

import (
	"fmt"
	"math"
	"strconv"
)

type C complex64

var formats = []string{
` + formats.String() + `}

func main() {
	inf, nan := float32(math.Inf(1)), float32(math.NaN())
	a, b, c, d := complex64(0.1+0.2i), complex64(-1.0/3-0.25i), complex64(0), complex(float32(math.Copysign(0, -1)), float32(math.Copysign(0, -1)))
	e, g, h := complex(float32(1e21), 1e-7), complex(inf, -inf), complex(nan, 123456.79)
	var k C = 3 - 4i
	vals := []any{a, b, c, d, e, g, h, k}
` + static.String() + `
	for _, f := range formats {
		for i := range vals {
			fmt.Print(fmt.Sprintf(f, vals[i]), "|")
		}
		fmt.Println()
	}
	fmt.Println(a, b, c, d, e, g, h, k)
	fmt.Println(vals...)
	fmt.Printf("%T %T %#v %v\n", a, k, k, []complex64{a, b})
	fmt.Printf("%v\n", map[complex64]C{a: k, b: 1, c: 3})
	for _, z := range []complex64{a, b, e, g, h} {
		w := complex128(z)
		fmt.Println(strconv.FormatComplex(w, 'g', -1, 64), strconv.FormatComplex(w, 'e', 3, 64), strconv.FormatComplex(w, 'g', -1, 128))
		p, err := strconv.ParseComplex(strconv.FormatComplex(w, 'g', -1, 64), 64)
		fmt.Println(complex64(p) == z || z != z, err)
	}
}
`
	goDiffRun(t, src)
}
