package main

// fmt.Print/Sprint add spaces between operands when neither is a string;
// a reference to a string counts as a string (GBC prints the string).
// show's read-only *string parameter and &x are lowered to ref[string];
// Go prints the addresses instead, so this is not gocompat.

import "fmt"

func show(s *string, n int) string { return fmt.Sprint(s, n, s, 1, 2) }

func main() {
	x := "ab"
	fmt.Println(show(&x, 7))
	fmt.Print(&x, 3, "\n")
	fmt.Println(fmt.Sprint(3, &x, 4))
}
