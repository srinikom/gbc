//go:build gbc

package main

// Misuse of complex64 (docs/design/0056-float32.md decision 6).

func uses(c, d complex64, z complex128, f float32, x float64) {
	_ = c + z           // ERROR type "mismatched types complex64 and complex128"
	_ = c + f           // ERROR type "mismatched types complex64 and float32"
	_ = c < d           // ERROR type "operator < not defined on c (type complex64)"
	_ = complex(f, x)   // ERROR type "mismatched types float32 and float64"
	_ = complex64(f)    // ERROR type "cannot convert f (type float32) to type complex64"
	_ = float32(c)      // ERROR type "cannot convert c (type complex64) to type float32"
	var w complex64 = z // ERROR type "cannot use z"
	_ = w
	var r float64 = real(c) // ERROR type "cannot use real("
	_ = r
}

const (
	bad1 complex64 = 1e39 + 1i            // ERROR type "overflows"
	bad2           = complex64(1i * 4e38) // ERROR type "overflows"
	ok1  complex64 = 1e300i * 1e-300
)

func main() {}
