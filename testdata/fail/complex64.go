package main

// Misuse of complex64 in Go input (docs/design/0056-float32.md decision
// 6): Go's own type errors, reported by go/types.

func main() {
	c := complex(float32(1), 2)
	z := 1 + 2i
	f := float32(0.5)
	_ = c + z               // ERROR type "mismatched types complex64 and complex128"
	_ = c < c               // ERROR type "operator < not defined on complex64"
	_ = complex64(f)        // ERROR type "cannot convert f (variable of type float32) to type complex64"
	var r float64 = real(c) // ERROR type "cannot use real(c) (value of type float32) as float64 value in variable declaration"
	_ = r
}
