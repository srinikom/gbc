//go:build gbc

package main

// Type arguments of generic function values inferred from owning function
// types (docs/design/0029-generic-function-values.md decision 2): struct
// fields, composite literal elements, assignments to fields and slice
// elements, append. Go infers only for assignments, arguments of
// functions and results; 0029 also takes composite literal elements and
// append's arguments as targets, so the Go twin at the end of the file
// writes those instances out.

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

type op struct {
	name string
	f    *func(int, int) int
}

type unit struct {
	show  *func(float64) string
	twice *func(float64) float64
}

func main() {
	ops := []op{{"max", Max}, {name: "sum", f: &func(a, b int) int { return a + b }}}
	ops[1].f = Max
	for i := range ops {
		fmt.Println(ops[i].name, ops[i].f(4, 7))
	}

	u := unit{show: Show, twice: Double}
	fmt.Println(u.show(u.twice(1.25)))

	fs := []*func(int64) int64{Double, &func(x int64) int64 { return -x }}
	fs = append(fs, Double)
	fs[1] = Double
	for i := range fs {
		fmt.Println(fs[i](3))
	}

	var g *func(int) string = Show
	fmt.Println(g(9))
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
//	func Show[T Number](x T) string { return fmt.Sprint("<", x, ">") }
//
//	type op struct {
//		name string
//		f    func(int, int) int
//	}
//
//	type unit struct {
//		show  func(float64) string
//		twice func(float64) float64
//	}
//
//	func main() {
//		ops := []op{{"max", Max[int]}, {name: "sum", f: func(a, b int) int { return a + b }}}
//		ops[1].f = Max
//		for i := range ops {
//			fmt.Println(ops[i].name, ops[i].f(4, 7))
//		}
//		u := unit{show: Show[float64], twice: Double[float64]}
//		fmt.Println(u.show(u.twice(1.25)))
//		fs := []func(int64) int64{Double[int64], func(x int64) int64 { return -x }}
//		fs = append(fs, Double[int64])
//		fs[1] = Double
//		for i := range fs {
//			fmt.Println(fs[i](3))
//		}
//		var g func(int) string = Show
//		fmt.Println(g(9))
//	}
