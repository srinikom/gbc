//go:build gbc

package main

// Misuse of float32 (docs/design/0056-float32.md decisions 3-5).

type F float32

func uses(f, g float32, x float64, n int, e F) {
	_ = f + x         // ERROR type "mismatched types float32 and float64"
	_ = f < x         // ERROR type "mismatched types float32 and float64"
	_ = f + e         // ERROR type "mismatched types float32 and F"
	_ = f + n         // ERROR type "mismatched types float32 and int"
	_ = f % g         // ERROR type "operator % not defined on f (type float32)"
	_ = f & g         // ERROR type "operator & not defined on f (type float32)"
	_ = f << 1        // ERROR type "shifted operand f (type float32) must be integer"
	_ = ^f            // ERROR type "operator ^ not defined on f (type float32)"
	var d float64 = f // ERROR type "cannot use f"
	_ = d
	var h float32 = x // ERROR type "cannot use x"
	_ = h
	_ = float32("1.5") // ERROR type "cannot convert"
	_ = min(f, x)      // ERROR type "cannot use f (type float32) as type float64 in argument to min"
}

const (
	bad1 float32 = 1e39              // ERROR type "overflows"
	bad2 float32 = -3.5e38           // ERROR type "overflows"
	bad3         = float32(1e39)     // ERROR type "overflows"
	bad4 float32 = 1 + 1i            // ERROR type "truncated"
	bad5         = int(float32(0.1)) // ERROR type "truncated"
	bad6 float32 = 3e38 * 2          // ERROR type "overflows"
	ok1  float32 = 1e-50             // underflow to 0 is allowed
	ok2          = float32(3.4028234e38)
)

func main() {}
