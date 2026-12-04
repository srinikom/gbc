package main

// A result that borrows a temporary outlives it. (Before M53 T6 the
// temporary was a struct with a ref method; Go cannot call a pointer
// method on a call's result, so it is a slice here.)

func head(xs []int) *int { return &xs[0] }

func make1() []int { return []int{1} }

func main() {
	r := head(make1()) // ERROR lifetime "temporary value dropped while borrowed"
	println(*r)
}
