// gocompat

// Zero values and copies of a type parameter (docs/design/0072-
// translator-corpus-gaps-4.md decision 9 (B)): make([]R, n) and var z
// R constrain R with zeroable, so string, slice and struct results stay
// valid type arguments (a comparable type parameter too); a range copy
// of a T constrains T with copyable; samber/lo/parallel's Map with its
// signature (its goroutines writing result[_i] are a borrow error).
package main

import (
	"fmt"
	"strings"
)

func Map[T any, R any](xs []T, f func(T, int) R) []R {
	out := make([]R, len(xs))
	for i, x := range xs {
		out[i] = f(x, i)
	}
	return out
}

func Zero[T any]() T {
	var z T
	return z
}

func Times[T any](count int, f func(int) T) []T {
	result := make([]T, count)
	for i := 0; i < count; i++ {
		result[i] = f(i)
	}
	return result
}

// LoMap is lo/parallel's Map without its goroutines.
func LoMap[T, R any](collection []T, transform func(item T, index int) R) []R {
	result := make([]R, len(collection))

	for i, item := range collection {
		res := transform(item, i)

		result[i] = res
	}

	return result
}

// Keys is lo/parallel's GroupBy calling Map with a comparable result.
func Keys[T any, U comparable](xs []T, f func(T) U) []U {
	return Map(xs, func(x T, _ int) U { return f(x) })
}

type point struct {
	name string
	tags []string
}

func main() {
	fmt.Println(Map([]int{1, 2}, func(x, i int) int { return x*10 + i }))
	fmt.Println(Map([]int{1, 2}, func(x, i int) string { return fmt.Sprint(x * 10) }))
	fmt.Printf("%q\n", Map([]float64{0.5, 2}, func(x float64, i int) []string {
		return strings.Fields(strings.Repeat("ab ", i+1))
	}))
	ps := Map([]int{3}, func(x, i int) point { return point{name: fmt.Sprint("p", x), tags: []string{"t"}} })
	fmt.Println(ps[0].name, ps[0].tags)
	fmt.Printf("%q %d %v\n", Zero[string](), Zero[int](), Zero[[]int]() == nil)
	fmt.Println(Times(3, func(i int) string { return strings.Repeat("x", i) }))
	fmt.Println(Keys([]int{3, 4}, func(x int) string { return fmt.Sprint("k", x) }), Keys([]int{1, 2}, func(x int) bool { return x > 1 }))
	fmt.Println(LoMap([]int{1, 2, 3, 4}, func(x, i int) string { return fmt.Sprint(x*x, "@", i) }))
	fmt.Println(LoMap([]int{5, 6}, func(x, i int) int { return x + i }))
}
