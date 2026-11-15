package main

// Ownership of variadic arguments (M17): the callee borrows them; f(s...)
// is a shared borrow of s for the call.

func addAll(dst mut[[]int], xs ...int) {
	for _, x := range xs {
		*dst = append(*dst, x)
	}
}

func first(xs ...string) string {
	return xs[0] // ERROR move "cannot move out of"
}

func keep(xs ...int) view[int] { return xs }

func main() {
	s := []int{1, 2}
	addAll(mut(s), s...) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
	v := keep(1, 2)      // ERROR lifetime "temporary value dropped while borrowed"
	println(len(v))      // the arguments' array was destroyed at the end of the statement above
	name := "x"
	n := len(first(name, "y"))
	println(n, name) // ERROR move "use of moved value: name"
}
