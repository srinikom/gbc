package main

// Directive suggestions (M48 T4): a library function GBC lacks, used in
// a function the program never calls, suggests //gbc:unsupported above
// that function.

import "fmt"

func parse(s string) int {
	var n int
	fmt.Sscan(s, &n) // CANNOT "if the program never calls parse, add //gbc:unsupported \"uses fmt.Sscan\" above line 9"
	return n
}

func main() {
	fmt.Println("hello")
}
