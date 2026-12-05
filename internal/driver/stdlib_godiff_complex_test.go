package driver_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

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

// complexFormats are the directives the fmt test applies to complex
// values: the verbs Go formats complex values with (but %b %x %X, which
// GBC's float formatting lacks: docs/limitations.md), every flag, widths
// and precisions, and bad verbs.
func complexFormats() []string {
	var fs []string
	for _, verb := range []string{"v", "g", "G", "e", "E", "f", "F"} {
		for _, flags := range []string{"", "+", "-", " ", "0", "#", "+0", "- ", "#+", "-#0"} {
			for _, width := range []string{"", "1", "9", "17"} {
				for _, prec := range []string{"", ".0", ".1", ".3", ".12"} {
					fs = append(fs, "%"+flags+width+prec+verb)
				}
			}
		}
	}
	for _, verb := range []string{"d", "s", "q", "t", "c", "o", "U"} {
		for _, flags := range []string{"", "+", "#", "08.2"} {
			fs = append(fs, "%"+flags+verb)
		}
	}
	return fs
}

// TestComplexDifferentialFmt: fmt's formatting of complex values (0053
// decision 9) with constant formats (each directive applied to every
// value), run-time formats through []any, Println, %T, %#v and nested
// values.
func TestComplexDifferentialFmt(t *testing.T) {
	var static, formats strings.Builder
	for _, f := range complexFormats() {
		fmt.Fprintf(&formats, "\t%s,\n", strconv.Quote(f))
		fmt.Fprintf(&static, "\tfmt.Printf(%s, a, b, c, d, e, g, h, k)\n", strconv.Quote(strings.Repeat(f+"|", 8)+"\n"))
	}
	src := `package main

import (
	"fmt"
	"math"
)

type C complex128

type S struct {
	Z complex128
	N C
}

var formats = []string{
` + formats.String() + `}

func main() {
	inf, nan := math.Inf(1), math.NaN()
	a, b, c, d := 1+2i, -1.5-0.25i, complex(0, 0), complex(math.Copysign(0, -1), math.Copysign(0, -1))
	e, g, h := complex(1e21, 1e-7), complex(inf, -inf), complex(nan, 123456789.125)
	var k C = 3 - 4i
	vals := []any{a, b, c, d, e, g, h, k}
` + static.String() + `
	for _, f := range formats {
		for _, v := range vals {
			fmt.Print(fmt.Sprintf(f, v), "|")
		}
		fmt.Println()
	}
	fmt.Println(a, b, c, d, e, g, h, k)
	fmt.Print(a, b, "x", k, "\n")
	fmt.Println(vals...)
	fmt.Printf("%T %T %#v %#v %+v %v\n", a, k, k, S{1i, 2}, S{a, k}, []complex128{a, b})
	fmt.Printf("%v %#v\n", map[complex128]C{a: k, b: 1, complex(nan, 0): 2, c: 3}, map[C]bool{k: true})
	fmt.Printf("%6.2f|%-12.3e|%+g|%x\n", a, b, c, 7)
	s := fmt.Sprint(k, a)
	fmt.Println(s, len(s))
}
`
	goDiffRun(t, src)
}
