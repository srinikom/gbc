package driver_test

import (
	"encoding/hex"
	"fmt"
	"math"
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

// complexInputs are ParseComplex inputs: Go's own test cases (valid,
// syntax errors, range errors) and more.
var complexInputs = []string{
	"", " ", "(", ")", "()", "i", "+i", "-i", "1i", "+3i", "-3i", "3+4i", "3-4i", "(3+4i)", "(3+4i", "3+4i)",
	"-3.5-.25i", "1e10+1e-10i", "1e+10i", "1e400", "1e400i", "-1e400+1e400i", "1e-400+1i", "3.4e38+3.5e38i",
	"0x1p-2+0x1.8p3i", "0x1p-2", "0x1i", "0x1.fp+2i", "1_000+2_000i", "1__0i", "_1i", "1_i",
	"inf", "-Inf", "+infinity", "Infi", "infi", "-infi", "+Infinityi", "infinityi", "nan", "NaN", "NaNi",
	"+NaNi", "1+NaNi", "1-NaNi", "1++2i", "1+-2i", "1-+2i", "1+2j", "1+2ii", "1+2i ", " 1+2i", "1 + 2i",
	"1e", "1e+", "1e+i", "1ei", "1.5.3i", "..5i", ".5i", "5.i", "0.0", "-0-0i", "+0-0i", "nanni", "infinity+infinityi",
	"1e309+0i", "0+1e309i", "4e38+0i", "1.401298464324817e-45i", "(1)", "((1))", "(1i)", "1+i", "1-i",
}

// TestComplexDifferentialStrconv: strconv.FormatComplex over formats,
// precisions and bit sizes, ParseComplex over valid and invalid inputs
// (values and errors), and round trips (0053 decision 10).
func TestComplexDifferentialStrconv(t *testing.T) {
	var in strings.Builder
	for _, s := range complexInputs {
		fmt.Fprintf(&in, "\t%s,\n", strconv.Quote(s))
	}
	src := `package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

var inputs = []string{
` + in.String() + `}

func main() {
	for _, s := range inputs {
		for _, size := range []int{128, 64} {
			c, err := strconv.ParseComplex(s, size)
			fmt.Printf("%q %d: %v %v %v %v\n", s, size, c, err, errors.Is(err, strconv.ErrSyntax), errors.Is(err, strconv.ErrRange))
		}
	}
	inf, nan := math.Inf(1), math.NaN()
	vals := []complex128{0, complex(math.Copysign(0, -1), math.Copysign(0, -1)), 1 + 2i, -1.5 - 0.25i, 1e21 + 1e-7i,
		complex(1.0/3, -2.0/3), complex(inf, -inf), complex(nan, 1), 123456789.125 + 1e-300i, 3.4028235e38 + 1e-45i, 5e-324 + 1.7976931348623157e308i}
	for _, c := range vals {
		for _, f := range []byte{'e', 'E', 'f', 'g', 'G', 'b'} {
			for _, prec := range []int{-1, 0, 3, 17} {
				fmt.Println(strconv.FormatComplex(c, f, prec, 128), strconv.FormatComplex(c, f, prec, 64))
			}
		}
		for _, size := range []int{128, 64} {
			s := strconv.FormatComplex(c, 'g', -1, size)
			back, err := strconv.ParseComplex(s, size)
			fmt.Println(s, back, err, back == c || c != c)
		}
	}
}
`
	goDiffRun(t, src)
}

const complexStrconvProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"strconv"
)

func bits(f float64) string {
	if f != f {
		return "NaN"
	}
	return fmt.Sprintf("%x", math.Float64bits(f))
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		s := string(data)
		for _, size := range []int{128, 64} {
			c, err := strconv.ParseComplex(s, size)
			fmt.Println(bits(real(c)), bits(imag(c)), err)
			fmt.Println(strconv.FormatComplex(c, 'g', -1, size), strconv.FormatComplex(c, 'e', 4, size), strconv.FormatComplex(c, 'f', 2, size))
		}
		fmt.Println(".")
	}
}
`

func goComplexStrconvAnswer(s string) string {
	bits := func(f float64) string {
		if f != f {
			return "NaN"
		}
		return fmt.Sprintf("%x", math.Float64bits(f))
	}
	var b strings.Builder
	for _, size := range []int{128, 64} {
		c, err := strconv.ParseComplex(s, size)
		fmt.Fprintln(&b, bits(real(c)), bits(imag(c)), err)
		fmt.Fprintln(&b, strconv.FormatComplex(c, 'g', -1, size), strconv.FormatComplex(c, 'e', 4, size), strconv.FormatComplex(c, 'f', 2, size))
	}
	return b.String()
}

// FuzzComplexStrconv: strconv.ParseComplex of arbitrary text and
// FormatComplex of the result equal Go's (M69 T4). Run with go test
// ./internal/driver -run '^$' -fuzz FuzzComplexStrconv.
func FuzzComplexStrconv(f *testing.F) {
	for _, s := range complexInputs {
		f.Add(s)
	}
	c := startCoproc(f, "complexstrconv", complexStrconvProg)
	f.Fuzz(func(t *testing.T, s string) {
		if strings.ContainsAny(s, "\n\r") {
			return // one query per line
		}
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := goComplexStrconvAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}
