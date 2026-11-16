package main

// A generic slice iterator over data it does not own becomes a borrowing
// generic struct (M24, docs/design/0026-borrowing-generics.md), and a
// [S ~[]E, E cmp.Ordered] helper keeps its constraints.

import (
	"cmp"
	"fmt"
)

type Iter[T any] struct {
	s []T
	i int
}

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false // as bench/go/tokenize.go: callers stop at false
	}
	it.i++
	return &it.s[it.i-1], true
}

func (it *Iter[T]) Rest() []T { return it.s[it.i:] }

func IsSorted[S ~[]E, E cmp.Ordered](s S) bool {
	for i := 1; i < len(s); i++ {
		if s[i] < s[i-1] {
			return false
		}
	}
	return true
}

func main() {
	nums := []int{4, 8, 15, 16, 23, 42}
	it := Iter[int]{s: nums}
	a, _ := it.Next()
	b, _ := it.Next()
	fmt.Println(*a+*b, it.Rest(), IsSorted(nums))

	words := []string{"b", "a"}
	wi := Iter[string]{s: words[:]}
	for {
		w, ok := wi.Next()
		if !ok {
			break
		}
		fmt.Println(*w)
	}
	fmt.Println(IsSorted(words), len(words))
}
