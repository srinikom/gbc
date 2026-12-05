//go:build gbc

package main

// Misuse of complex128 (docs/design/0053-complex-numbers.md decisions 2-8).

type C complex128

func uses(c, d complex128, x float64, n int, e C) {
	_ = c < d         // ERROR type "operator < not defined on c (type complex128)"
	_ = c >= d        // ERROR type "operator >= not defined on c (type complex128)"
	_ = c % d         // ERROR type "operator % not defined on c (type complex128)"
	_ = c & d         // ERROR type "operator & not defined on c (type complex128)"
	_ = c << 1        // ERROR type "shifted operand c (type complex128) must be integer"
	_ = c + x         // ERROR type "mismatched types complex128 and float64"
	_ = c + e         // ERROR type "mismatched types complex128 and C"
	_ = complex128(x) // ERROR type "cannot convert x (type float64) to type complex128"
	_ = float64(c)    // ERROR type "cannot convert c (type complex128) to type float64"
	_ = int(c)        // ERROR type "cannot convert c (type complex128) to type int"
	var f float64 = c // ERROR type "cannot use c"
	_ = f
	_ = complex(x, n)  // ERROR type "mismatched types float64 and int"
	_ = complex(n, n)  // ERROR type "arguments have type int, expected floating-point"
	_ = complex(c, 1)  // ERROR type "arguments have type complex128, expected floating-point"
	_ = real(x)        // ERROR type "x (type float64) is not a complex number"
	_ = imag("s")      // ERROR type "is not a complex number"
	_ = complex(1i, 2) // ERROR type "must be a real number"
	_ = min(c, d)      // ERROR type "complex128 values cannot be ordered (argument to min)"
	_ = -"s"           // ERROR type "operator - not defined"
	_ = ^c             // ERROR type "operator ^ not defined on c (type complex128)"
	var w complex64    // ERROR unsupported "complex64 is not supported by GBC: its parts are float32"
	_ = w
}

const (
	bad1         = 1i / 0            // ERROR type "division by zero"
	bad2 float64 = 1 + 1i            // ERROR type "truncated"
	bad3         = complex128(1e400) // ERROR type "overflows"
	bad4         = int(2 + 0.5i)     // ERROR type "truncated"
	ok1          = int(2 + 0i)
	ok2  float64 = 3 + 0i
)

func main() {}
