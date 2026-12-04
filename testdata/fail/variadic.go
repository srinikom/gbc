package main

// Ownership of variadic arguments (M17). In Go input a variadic call
// passes a slice literal of its arguments, which moves them; f(s...) is a
// shared borrow of s for the call. A result borrowing the variadic
// arguments: gbcsyntax/fail/variadic_gbc.go.

func addAll(dst *[]int, xs ...int) {
	for _, x := range xs {
		*dst = append(*dst, x)
	}
}

func first(xs ...string) string {
	//gbc:move
	return xs[0] // ERROR move "cannot move out of"
}

func main() {
	s := []int{1, 2}
	addAll(&s, s...) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
	name := "x"
	//gbc:move
	n := len(first(name, "y"))
	println(n, name) // ERROR move "use of moved value: name"
}
