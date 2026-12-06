package main

// Misuse of float32 in Go input (docs/design/0056-float32.md): Go's own
// type errors, reported by go/types.

func main() {
	var f float32 = 0.5
	x := 1.5
	_ = f + x                // ERROR type "mismatched types float32 and float64"
	_ = f % f                // ERROR type "operator % not defined on f (variable of type float32)"
	_ = f << 1               // ERROR type "shifted operand f (variable of type float32) must be integer"
	var d float64 = f        // ERROR type "cannot use f (variable of type float32) as float64 value in variable declaration"
	const big float32 = 1e39 // ERROR type "as float32 value in constant declaration (overflows)"
	_ = float32(1e39)        // ERROR type "cannot convert 1e39 (untyped float constant 1e+39) to type float32"
	_ = int(float32(0.1))    // ERROR type "cannot convert float32(0.1) (constant 0.1 of type float32) to type int"
	_, _ = d, big
}
