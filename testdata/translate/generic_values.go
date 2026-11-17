package main

import (
	"fmt"
	"strings"
)

// Generic functions and methods of generic types used as function values
// (docs/design/0029-generic-function-values.md): explicit instances,
// instances inferred from the target type, and method values. The
// translator keeps the Go signatures of functions used as values, so
// their parameters stay owned where GBC would otherwise borrow them.

type Number interface {
	~int | ~int64 | ~float64
}

func Double[T Number](x T) T { return x + x }

func Show[T any](x T) string { return fmt.Sprint("<", x, ">") }

func Upper(s string) string { return strings.ToUpper(s) }

// Map ranges over Copy elements: ranging over []T for an unconstrained T
// copies T values, which GBC rejects (docs/limitations.md).
func Map[T Number, U any](xs []T, f func(T) U) []U {
	out := make([]U, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func apply(words []string, f func(string) string) []string {
	out := []string{}
	for _, w := range words {
		out = append(out, f(w))
	}
	return out
}

type Stack[T any] struct{ items []T }

func (s *Stack[T]) Push(x T) { s.items = append(s.items, x) }

func (s *Stack[T]) Len() int { return len(s.items) }

func each(words []string, f func(string)) {
	for _, w := range words {
		f(w)
	}
}

func main() {
	words := []string{"go", "gbc"}
	fmt.Println(apply(words, Upper))
	fmt.Println(apply(words, Show[string]))
	var show func(string) string = Show
	fmt.Println(show("x"))
	fmt.Println(Map([]float64{0.5, 2}, Show))
	fmt.Println(Map([]int{1, 2}, Double[int]))

	var s Stack[string]
	each(words, s.Push)
	push := s.Push
	push("rust")
	n := s.Len
	fmt.Println(n(), s.items)
}
