package main

// Directive suggestions (M48 T4): a slice or map used after Go shared it
// suggests //gbc:clone above the statement that moved it.
// TestSuggestionsResolve applies the suggestions and translates again.

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b) // CANNOT "add //gbc:clone above line 11 to copy here"

	x := map[string]int{"k": 1}
	y := x
	y["k"] = 2
	fmt.Println(x["k"], y["k"]) // CANNOT "add //gbc:clone above line 16 to copy here"
}
