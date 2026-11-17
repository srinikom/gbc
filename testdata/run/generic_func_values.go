// gocompat
package main

// Instances of generic functions as function values
// (docs/design/0029-generic-function-values.md decisions 1 and 3):
// assigned to variables, passed as arguments and called through; an
// instance used both as a value and in direct calls is one function;
// generic code passes G[T] on. Storing instances in struct fields and
// slices needs owning function types: run/generic_func_values_own.go.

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

// Copy type arguments only: the translator test (TestTranslateCorpus)
// borrows non-Copy parameters, which function values of Go signatures do
// not allow yet (M28 T3).
func Show[T Number](x T) string { return fmt.Sprint("<", x, ">") }

func Pair[K, V Number](k K, v V) string { return fmt.Sprint(k, "=", v) }

func apply(xs []int, f func(int) int) []int {
	out := make([]int, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func fold(xs []float64, start float64, f func(float64, float64) float64) float64 {
	acc := start
	for _, x := range xs {
		acc = f(acc, x)
	}
	return acc
}

// Map is generic code that receives a function value.
func Map[T Number, U any](xs []T, f func(T) U) []U {
	out := make([]U, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

// ShowAll passes the instance Show[T] of its own type parameter on.
func ShowAll[T Number](xs []T) string {
	shown := Map[T, string](xs, Show[T])
	out := ""
	for i := range shown {
		out += shown[i]
	}
	return out
}

// Twice returns an instance for its caller's type argument.
func Twice[T Number]() func(T) T {
	return Double[T]
}

type Celsius float64

func main() {
	// variables
	d := Double[int]
	var s func(float64) string = Show[float64]
	fmt.Println(d(21), s(0.5))

	// reassignment between instances of the same signature
	m := Max[int]
	fmt.Println(m(3, 9))
	m = func(a, b int) int { return a - b }
	fmt.Println(m(3, 9))

	// arguments
	fmt.Println(apply([]int{1, 2, 3}, Double[int]))
	fmt.Println(fold([]float64{1.5, 4, 2}, 0, Max[float64]))

	// an instance chosen at run time
	pick := Double[int64]
	if len(s(1)) > 5 {
		pick = func(x int64) int64 { return x }
	}
	fmt.Println(pick(8))

	// two type parameters, named types
	p := Pair[int, Celsius]
	fmt.Println(p(7, 21.5), Double[Celsius](1.25))

	// the same instance called directly and through a value
	dd := Double[float64]
	fmt.Println(Double[float64](2.5), dd(2.5), Double(2.5))

	// generic code passing instances on
	fmt.Println(ShowAll([]int{1, 2, 3}))
	fmt.Println(ShowAll([]float64{0.5, 2}))
	fmt.Println(Twice[int]()(4), Twice[float64]()(0.25))
	fmt.Println(Map([]int{10, 20}, Show[int]))
}
