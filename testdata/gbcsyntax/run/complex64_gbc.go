//go:build gbc

package main

// complex64 in GBC syntax (docs/design/0056-float32.md decision 6):
// constants with float32 parts, complex/real/imag over float32, Go's
// multiplication and division, conversions, ==, ++ and compound
// assignment, map keys, boxing into any and type switches, borrows of
// complex64 values and print/println.

import "fmt"

type C complex64

type Pt struct {
	at   complex64
	name string
}

const k complex64 = 0.1 + 0.2i

func scale(p mut[Pt], f complex64) { p.at *= f }

func norm2(c ref[complex64]) float32 { return real(*c)*real(*c) + imag(*c)*imag(*c) }

func kind(x any) string {
	switch x.(type) {
	case complex64:
		return "complex64"
	case complex128:
		return "complex128"
	case C:
		return "C"
	}
	return "other"
}

func main() {
	c := complex(float32(1.5), -2)
	d := c*3i + 1
	fmt.Println(c, d, real(d), imag(d), k, real(k)*3, complex128(k))
	var zero complex64
	fmt.Println(c/zero, 1/zero, c*c, c/d, -c, c == complex64(complex128(c)), c != d)
	c++
	c -= 1i
	c *= 2
	c /= 4
	fmt.Println(c, norm2(&c))
	m := map[complex64]string{1i: "i", 1: "one"}
	m[0] = "zero"
	fmt.Println(len(m), m[1i], m)
	var x C = 3 + 4i
	x = x * x
	fmt.Println(x, complex64(x), kind(x), kind(c), kind(complex128(c)))
	p := Pt{at: 1 + 1i, name: "p"}
	scale(mut(p), 2i)
	fmt.Println(p.at, p.name)
	fmt.Printf("%v %.2f %T %T\n", c, c, c, x)
	print(c, "\n")
	println(k)
}

// Equivalent Go program (go run prints the golden; print/println use
// GBC's float format, Go 1.25+ prints shortest digits:
// docs/limitations.md): the same with scale(&p, 2i) and func scale(p
// *Pt, f complex64), norm2(c *complex64).
