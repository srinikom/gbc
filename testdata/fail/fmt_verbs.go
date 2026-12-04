package main

// fmt * operands must be integers in constant formats (M22,
// docs/design/0024-go-compat-gaps.md decision 3); run-time formats print
// %!(BADWIDTH) and %!(BADPREC) instead (run/fmt_verbs.go).

import "fmt"

func main() {
	fmt.Printf("%*d\n", "5", 1)                 // ERROR translate "fmt.Printf width * needs an int operand, have string"
	fmt.Printf("%.*f\n", 2.5, 1.0)              // ERROR translate "fmt.Printf precision * needs an int operand, have float64"
	s := fmt.Sprintf("%-*.*s|", 4, true, "abc") // ERROR translate "fmt.Sprintf precision * needs an int operand, have bool"
	fmt.Printf("%*d %T\n", 3, 1)                // ERROR translate "fmt.Printf format has 2 verbs and 1 * operands but 2 arguments"
	fmt.Printf("%*\n", 3)                       // ERROR translate "fmt.Printf format has unsupported verb %'\n'"
	w := 4
	fmt.Printf("%*d\n", &w, 1) // ERROR translate "fmt.Printf width * needs an int operand, have ref[int]"
	fmt.Println(s)
}
