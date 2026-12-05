// gocompat

package main

// complex128 from Go input (docs/design/0053-complex-numbers.md):
// constants, the built-ins, Go's multiplication and division (special
// values, no panic on a zero divisor), ==, ++ and compound assignment,
// map keys and their print order, interfaces, generics, struct fields,
// slices and pointers.

import (
	"fmt"
	"math"
)

type C complex128

type pair struct {
	a, b complex128
}

const k = 2i * 2i
const big = 1e300 + 1e300i
const third = 1 / 3i

func div(a, b complex128) complex128 { return a / b }
func mul(a, b complex128) complex128 { return a * b }

func eq[T comparable](a, b T) bool { return a == b }

type number interface{ ~float64 | ~complex128 }

func sum[T number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func describe(x any) string {
	switch v := x.(type) {
	case complex128:
		return fmt.Sprint("complex128 ", v)
	case C:
		return fmt.Sprint("C ", v)
	}
	return "other"
}

func rotate(p *complex128) { *p *= 1i }

func (c C) Abs2() float64 { return real(c)*real(c) + imag(c)*imag(c) }

func main() {
	c := complex(1.5, -2)
	d := c*3i + 1
	fmt.Println(c, d, real(d), imag(d))
	var f float64 = k
	var n int = k
	fmt.Println(k, f, n, real(k), imag(big), third, real(third) == 0)
	inf := math.Inf(1)
	nan := math.NaN()
	z := complex(0, 0)
	fmt.Println(div(1, z), div(c, z), div(complex(inf, 0), 1), div(1, complex(inf, inf)))
	fmt.Println(mul(complex(inf, inf), 1), mul(complex(nan, 0), 1i), div(complex(nan, nan), 0))
	fmt.Println(div(complex(1e308, 1e308), complex(1e-308, 1e-308)), mul(complex(1e200, 1e200), complex(1e200, -1e200)))
	negz := complex(math.Copysign(0, -1), math.Copysign(0, -1))
	fmt.Println(negz, -c, +c, c == complex(1.5, -2), c != d, -z)
	c++
	c -= 1i
	c *= 2
	c /= 4
	c--
	fmt.Println(c)
	m := map[complex128]string{1i: "i", 1: "one", complex(nan, 0): "nan"}
	m[negz] = "zero"
	m[0] = "zero2"
	_, found := m[complex(nan, 0)]
	fmt.Println(len(m), m[1i], m, found)
	var x C = 3 + 4i
	x = x * x
	fmt.Println(x, complex128(x), x.Abs2(), describe(x), describe(complex128(x)), describe(1))
	fmt.Println(eq(c, c), eq(complex(nan, 0), complex(nan, 0)))
	fmt.Println(sum([]complex128{1, 2i, 3 + 3i}), sum([]C{1i, 1i}), sum([]float64{0.5, 0.25}))
	p := pair{1, 2i}
	fmt.Println(p, p.a+p.b)
	fmt.Printf("%v %.2f %+.3e %8.1g %T %T %v\n", c, c, c, c, c, x, p)
	arr := []complex128{1, 2i, 3 + 3i}
	rotate(&arr[2])
	fmt.Println(arr, [2]complex128{1 + 1i})
	var e any = 2 + 0i
	if v, ok := e.(complex128); ok {
		fmt.Println("asserted", v)
	}
}
