// Package coll declares generic functions and types used from main with
// several type arguments (0023, 0031 decision 1).
package coll

type Number interface{ ~int | ~float64 }

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func Map[T Number, U any](xs []T, f func(T) U) []U {
	var out []U
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

type Stack[T any] struct{ items []T }

func (s *Stack[T]) Push(v T) { s.items = append(s.items, v) }

func (s *Stack[T]) Len() int { return len(s.items) }

// Top copies the top element, which needs a Copy type argument.
func Top[T Number](s *Stack[T]) T { return s.items[len(s.items)-1] }

type Counter[K comparable] struct{ m map[K]int }

func NewCounter[K comparable]() *Counter[K] { return &Counter[K]{m: map[K]int{}} }

func (c *Counter[K]) Add(k K) { c.m[k]++ }

func (c *Counter[K]) Get(k K) int { return c.m[k] }
