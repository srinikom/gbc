//go:build gbc

package main

// complex128 in GBC syntax (docs/design/0053-complex-numbers.md):
// constants, the built-ins, Go's multiplication and division (no panic
// on a zero divisor), ==, ++ and compound assignment, map keys, boxing
// into any and type switches, generics, borrows of complex values and
// print/println.

import "fmt"

type C complex128

type Pt struct {
	at   complex128
	name string
}

const four = 2i * 2i           // untyped complex constant -4+0i
const half float64 = four / -8 // imaginary part 0: a float64
const huge = 1e300 + 1e300i

func scale(p mut[Pt], k complex128) { p.at *= k }

func norm2(c ref[complex128]) float64 { return real(*c)*real(*c) + imag(*c)*imag(*c) }

func same[T comparable](a, b T) bool { return a == b }

func kind(x any) string {
	switch v := x.(type) {
	case complex128:
		return fmt.Sprint("complex128 ", v)
	case C:
		return fmt.Sprint("C ", v)
	}
	return "other"
}

func main() {
	c := complex(1.5, -2)
	d := c*3i + 1
	fmt.Println(c, d, real(d), imag(d), four, half, real(huge))
	var zero complex128
	inf := 1 / real(zero)
	nan := inf - inf
	fmt.Println(c/zero, 1/zero, complex(inf, 0)/2, 1/complex(inf, inf))
	fmt.Println(complex(inf, inf)*1, complex(nan, 0)*1i, complex(nan, nan)/zero)
	n := -zero
	fmt.Println(n, -c, c == complex(1.5, -2), c != d, complex(nan, 0) == complex(nan, 0))
	c++
	c -= 1i
	c *= 2
	c /= 4
	fmt.Println(c, norm2(&c))
	m := map[complex128]string{1i: "i", 1: "one"}
	m[n] = "minus zero"
	m[0] = "zero"
	fmt.Println(len(m), m[1i], m)
	var x C = 3 + 4i
	x = x * x
	fmt.Println(x, complex128(x), kind(x), kind(complex128(x)), kind(1))
	fmt.Println(same(c, c), same(complex(nan, 0), complex(nan, 0)))
	p := Pt{at: 1 + 1i, name: "p"}
	scale(mut(p), 2i)
	fmt.Println(p.at, p.name)
	fmt.Printf("%v %.2f %T %T\n", c, c, c, x)
	print(c, "\n")
	println(complex(-0.5, 1e10))
}

// The equivalent Go program (its go run output is the golden):
//
// package main
//
// import "fmt"
//
// type C complex128
//
// type Pt struct {
// 	at   complex128
// 	name string
// }
//
// const four = 2i * 2i
// const half float64 = four / -8
// const huge = 1e300 + 1e300i
//
// func scale(p *Pt, k complex128) { p.at *= k }
//
// func norm2(c *complex128) float64 { return real(*c)*real(*c) + imag(*c)*imag(*c) }
//
// func same[T comparable](a, b T) bool { return a == b }
//
// func kind(x any) string {
// 	switch v := x.(type) {
// 	case complex128:
// 		return fmt.Sprint("complex128 ", v)
// 	case C:
// 		return fmt.Sprint("C ", v)
// 	}
// 	return "other"
// }
//
// func main() {
// 	c := complex(1.5, -2)
// 	d := c*3i + 1
// 	fmt.Println(c, d, real(d), imag(d), four, half, real(huge))
// 	var zero complex128
// 	inf := 1 / real(zero)
// 	nan := inf - inf
// 	fmt.Println(c/zero, 1/zero, complex(inf, 0)/2, 1/complex(inf, inf))
// 	fmt.Println(complex(inf, inf)*1, complex(nan, 0)*1i, complex(nan, nan)/zero)
// 	n := -zero
// 	fmt.Println(n, -c, c == complex(1.5, -2), c != d, complex(nan, 0) == complex(nan, 0))
// 	c++
// 	c -= 1i
// 	c *= 2
// 	c /= 4
// 	fmt.Println(c, norm2(&c))
// 	m := map[complex128]string{1i: "i", 1: "one"}
// 	m[n] = "minus zero"
// 	m[0] = "zero"
// 	fmt.Println(len(m), m[1i], m)
// 	var x C = 3 + 4i
// 	x = x * x
// 	fmt.Println(x, complex128(x), kind(x), kind(complex128(x)), kind(1))
// 	fmt.Println(same(c, c), same(complex(nan, 0), complex(nan, 0)))
// 	p := Pt{at: 1 + 1i, name: "p"}
// 	scale(&p, 2i)
// 	fmt.Println(p.at, p.name)
// 	fmt.Printf("%v %.2f %T %T\n", c, c, c, x)
// 	print(c, "\n")
// 	println(complex(-0.5, 1e10))
// }
