package main

// Instances of generic functions stored as owning function values
// (docs/design/0029-generic-function-values.md decision 1, 0004): in
// struct fields and slices, next to closures, and called through.
// An instance captures nothing, so storing it allocates no environment.
// The Go twin is at the end of the file.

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

func Show[T any](x T) string { return fmt.Sprint("<", x, ">") }

type op struct {
	name string
	f    *func(int, int) int
}

// table stores the instance of its own type parameter.
func table[T Number]() []*func(T) T {
	return []*func(T) T{Double[T], &func(x T) T { return x * 3 }}
}

func main() {
	ops := []op{{"max", Max[int]}, {"pair", &func(a, b int) int { return a*10 + b }}}
	for i := range ops {
		fmt.Println(ops[i].name, ops[i].f(4, 7))
	}

	fs := []*func(int) string{Show[int], &func(x int) string { return fmt.Sprint(x * x) }}
	fs = append(fs, Show[int])
	for i := range fs {
		fmt.Println(fs[i](5))
	}

	var g *func(float64, float64) float64 = Max[float64]
	h := g // owning function values move
	fmt.Println(h(1.5, -2))

	ts := table[float64]()
	for i := range ts {
		fmt.Println(ts[i](0.5))
	}
}

// Go twin (same output):
//
//	package main
//
//	import "fmt"
//
//	type Number interface {
//		~int | ~int64 | ~float64
//	}
//
//	func Double[T Number](x T) T { return x + x }
//
//	func Max[T Number](a, b T) T {
//		if a > b {
//			return a
//		}
//		return b
//	}
//
//	func Show[T any](x T) string { return fmt.Sprint("<", x, ">") }
//
//	type op struct {
//		name string
//		f    func(int, int) int
//	}
//
//	func table[T Number]() []func(T) T {
//		return []func(T) T{Double[T], func(x T) T { return x * 3 }}
//	}
//
//	func main() {
//		ops := []op{{"max", Max[int]}, {"pair", func(a, b int) int { return a*10 + b }}}
//		for i := range ops {
//			fmt.Println(ops[i].name, ops[i].f(4, 7))
//		}
//		fs := []func(int) string{Show[int], func(x int) string { return fmt.Sprint(x * x) }}
//		fs = append(fs, Show[int])
//		for i := range fs {
//			fmt.Println(fs[i](5))
//		}
//		var g func(float64, float64) float64 = Max[float64]
//		h := g
//		fmt.Println(h(1.5, -2))
//		ts := table[float64]()
//		for i := range ts {
//			fmt.Println(ts[i](0.5))
//		}
//	}
