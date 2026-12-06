package main

// complex64 is not a GBC type yet (docs/design/0056-float32.md; M88
// T5): Go input using it is rejected with the reason.

import "fmt"

func half(c complex64) float64 { return float64(real(c)) } // CANNOT "complex64 is not supported by GBC: not implemented yet"

func main() {
	var f float32 = 1.5
	fmt.Println(half(1+2i), f)
}
