package main

import (
	"cmp"
	"fmt"
)

// A Go program using generics: a stack with pointer receivers, a set
// over a map, and generic helpers. The translator keeps the type
// parameters and infers borrows as for ordinary code.

type Number interface {
	~int | ~int64 | ~float64
}

type Stack[T any] struct {
	items []T
}

func (s *Stack[T]) Push(x T) {
	s.items = append(s.items, x)
}

func (s *Stack[T]) Len() int {
	return len(s.items)
}

// Top borrows the top element: returning it by value would copy a T,
// which GBC cannot do for an unconstrained type parameter.
func Top[T Number](s *Stack[T]) T {
	return s.items[len(s.items)-1]
}

type Counter[K comparable] struct {
	counts map[K]int
}

func NewCounter[K comparable]() *Counter[K] {
	return &Counter[K]{counts: map[K]int{}}
}

func (c *Counter[K]) Add(k K) {
	c.counts[k]++
}

func (c *Counter[K]) Get(k K) int {
	return c.counts[k]
}

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func MaxOf[T cmp.Ordered](xs []T) T {
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func Apply[T Number](xs []T, f func(T) T) {
	for i := range xs {
		xs[i] = f(xs[i])
	}
}

func main() {
	s := &Stack[int]{}
	for i := 1; i <= 4; i++ {
		s.Push(i * i)
	}
	fmt.Println(s.Len(), Top(s))
	c := NewCounter[int]()
	for _, k := range []int{3, 1, 3, 3, 2} {
		c.Add(k)
	}
	fmt.Println(c.Get(3), c.Get(1), c.Get(9))
	xs := []float64{1.5, 2.5, 4}
	Apply(xs, func(x float64) float64 { return x * 2 })
	fmt.Println(Sum(xs), MaxOf(xs), MaxOf([]int{4, 9, 2}))
}
