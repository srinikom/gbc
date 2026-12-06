// gocompat

package main

// complex64 from Go input (docs/design/0056-float32.md decision 6):
// constants with parts rounded to float32, complex/real/imag over
// float32, Go's multiplication (in float64, narrowed) and division
// (complex128div of the widened operands, narrowed), conversions to and
// from complex128, ==, map keys, interfaces, generics, fmt and strconv.

import (
	"fmt"
	"math"
	"strconv"
)

type C64 complex64

type wave struct {
	amp   complex64
	label string
}

func sum[T complex64 | complex128](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func main() {
	c := complex(float32(0.1), -2)
	d := c*3i + 1
	fmt.Println(c, d, real(d), imag(d), complex128(c), complex64(complex128(c)) == c)
	const k complex64 = 0.1 + 0.2i
	fmt.Println(k, real(k)*3, complex128(k), k == complex64(0.1+0.2i))
	var zero complex64
	inf := float32(math.Inf(1))
	nan := float32(math.NaN())
	fmt.Println(c/zero, 1/zero, complex(inf, 0)/2, 1/complex(inf, inf), complex(nan, 0)*1i)
	big, tiny := complex(float32(3e38), 3e38), complex(float32(1e-30), 1e-30)
	fmt.Println(complex(inf, inf)*1, big*big, tiny*tiny, big/tiny, tiny/big, big*complex(float32(2), 0))
	x := complex(float32(1)/3, float32(2)/3)
	y := complex(float32(0.7), float32(-0.3))
	fmt.Println(x*y, x/y, x+y, x-y, -x, x == y, x != y)
	x++
	x -= 1i
	x *= 2
	x /= 4
	fmt.Println(x)
	var n C64 = 3 + 4i
	n = n * n
	fmt.Println(n, complex64(n), real(n))
	m := map[complex64]string{1i: "i", 1: "one"}
	m[complex(float32(math.Copysign(0, -1)), 0)] = "minus zero"
	m[0] = "zero"
	fmt.Println(len(m), m[1i], m)
	var a any = c
	switch v := a.(type) {
	case complex128:
		fmt.Println("complex128", v)
	case complex64:
		fmt.Println("complex64", v)
	}
	w := wave{amp: 2 - 1i, label: "w"}
	w.amp *= w.amp
	fmt.Println(w, sum([]complex64{1, 2i, 0.5 + 0.5i}))
	fmt.Printf("%v %.2f %+.3e %8.1g %T %T %v\n", c, c, c, c, c, n, []complex64{c, k})
	fmt.Println(strconv.FormatComplex(complex128(c), 'g', -1, 64), strconv.FormatComplex(complex128(c), 'g', -1, 128))
	p, err := strconv.ParseComplex("(0.1+3.4e39i)", 64)
	fmt.Println(p, err, complex64(p))
}
