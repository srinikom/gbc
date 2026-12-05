package main

// complex64 (and float32) are not GBC types
// (docs/design/0053-complex-numbers.md decision 2): Go input using them
// is rejected with the reason.

import "fmt"

func half(c complex64) float64 { return float64(real(c)) } // CANNOT "complex64 is not supported by GBC: its parts are float32, which GBC does not have"

func main() {
	var f float32 = 1.5 // CANNOT "float32 is not supported by GBC: GBC has no float32"
	fmt.Println(half(1+2i), f)
}
