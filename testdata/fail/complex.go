package main

// Misuse of complex numbers in Go input (docs/design/0053-complex-numbers.md):
// Go's own type errors, reported by go/types.

func main() {
	c, d := 1+2i, 3i
	x := 1.5
	_ = c < d         // ERROR type "operator < not defined on complex128"
	_ = c % d         // ERROR type "operator % not defined on c (variable of type complex128)"
	_ = c + x         // ERROR type "mismatched types complex128 and float64"
	_ = complex128(x) // ERROR type "cannot convert x (variable of type float64) to type complex128"
	_ = float64(c)    // ERROR type "cannot convert c (variable of type complex128) to type float64"
	_ = real(x)       // ERROR type "argument has type float64, expected complex type"
	_ = min(c, d)     // ERROR type "cannot be ordered"
	const z = 1i / 0  // ERROR type "division by zero"
	var f float64 = d // ERROR type "cannot use d (variable of type complex128) as float64 value in variable declaration"
	_ = f
}
