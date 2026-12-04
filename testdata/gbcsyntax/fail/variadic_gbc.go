//go:build gbc

package main

// Split from fail/variadic.go (M53 T6): a result borrowing the variadic
// arguments' array. Go input lowers a variadic parameter to an owned
// slice, and //gbc:result borrows(xs) cannot name a variadic parameter.

func keep(xs ...int) view[int] { return xs }

func main() {
	v := keep(1, 2) // ERROR lifetime "temporary value dropped while borrowed"
	println(len(v)) // the arguments' array was destroyed at the end of the statement above
}
