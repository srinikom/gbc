package main

// fmt.Print/Sprint add spaces between operands when neither is a string;
// a reference to a string counts as a string (Go prints the string).

import "fmt"

func show(s ref[string], n int) string { return fmt.Sprint(s, n, s, 1, 2) }

func main() {
	x := "ab"
	fmt.Println(show(&x, 7))
	fmt.Print(&x, 3, "\n")
	fmt.Println(fmt.Sprint(3, &x, 4))
}
