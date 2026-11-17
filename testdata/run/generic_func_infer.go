// gocompat
package main

// Generic functions used as values without (all of) their type
// arguments: the arguments are inferred from the target function type,
// as in Go (docs/design/0029-generic-function-values.md decision 2):
// typed variables, assignments, arguments, results, and arguments of
// generic calls whose other arguments fix the type parameters first.
// Struct fields and composite literal elements need owning function
// types in GBC: run/generic_func_infer_own.go.

import "fmt"

type Number interface {
	~int | ~int64 | ~float64
}

func Double[T Number](x T) T { return x + x }

func Max[T Number](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func Show[T Number](x T) string { return fmt.Sprint("<", x, ">") }

func Convert[T, U Number](x T) U { return U(x) }

func Sum[T Number](xs ...T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func apply(xs []int, f func(int) int) []int {
	out := make([]int, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func Map[T Number, U any](xs []T, f func(T) U) []U {
	out := make([]U, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func Reduce[T Number](xs []T, start T, f func(T, T) T) T {
	acc := start
	for _, x := range xs {
		acc = f(acc, x)
	}
	return acc
}

// results: the function type of the result is the target
func doubler() func(float64) float64 { return Double }

func pick[T Number](max bool) func(T, T) T {
	if max {
		return Max
	}
	return func(a, b T) T { return a + b }
}

type Celsius float64

func main() {
	// typed variables
	var d func(int) int = Double
	var s func(float64) string = Show
	var c func(int) float64 = Convert // both type arguments from the target
	var c2 func(int) int64 = Convert[int] // one explicit, one inferred
	var sum func(...int64) int64 = Sum
	fmt.Println(d(4), s(2.5), c(3)/2, c2(7), sum(1, 2, 3))

	// assignments
	var m func(Celsius, Celsius) Celsius
	m = Max
	fmt.Println(m(21.5, 19))
	d = Double
	fmt.Println(d(5))

	// arguments of non-generic functions
	fmt.Println(apply([]int{1, 2, 3}, Double))

	// results
	fmt.Println(doubler()(1.25), pick[int](true)(3, 8), pick[int](false)(3, 8))

	// arguments of generic calls: T comes from the other arguments
	fmt.Println(Map([]int{10, 20}, Show))
	fmt.Println(Map([]float64{1, 2.5}, Double))
	fmt.Println(Reduce([]int64{4, 9, 2}, 0, Max))
	fmt.Println(Map[int, float64]([]int{1, 2}, Convert))
}
