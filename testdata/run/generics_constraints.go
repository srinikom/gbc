// gocompat
package main

// Constraints that refer to type parameters, in Go's usual shapes
// (docs/design/0026-borrowing-generics.md decisions 5 and 6): ~[]E and
// ~map[K]V type sets with the element types inferred from the argument
// (core-type inference), named slice and map types, and generic code
// calling generic code. Same source for go run.

import (
	"cmp"
	"fmt"
)

type Number interface {
	~int | ~int64 | ~float64
}

func Sum[S ~[]E, E Number](s S) E {
	var t E
	for i := range s {
		t += s[i]
	}
	return t
}

func MaxNum[S ~[]E, E Number](s S) E {
	m := s[0]
	for i := range s {
		if s[i] > m {
			m = s[i]
		}
	}
	return m
}

func IsSorted[S ~[]E, E cmp.Ordered](s S) bool {
	for i := 1; i < len(s); i++ {
		if s[i] < s[i-1] {
			return false
		}
	}
	return true
}

func Count[S ~[]E, E comparable](s S, x E) int {
	n := 0
	for i := range s {
		if s[i] == x {
			n++
		}
	}
	return n
}

func Total[M ~map[K]V, K comparable, V Number](m M) V {
	var t V
	for _, v := range m {
		t += v
	}
	return t
}

// generic code calling generic code: S and E satisfy Sum's constraints
// by implication
func SumBoth[S ~[]E, E Number](a, b S) E { return Sum(a) + Sum(b) }

type Ints []int

type Scores map[string]int

type Celsius float64

func main() {
	fmt.Println(Sum([]int{1, 2, 3}), Sum(Ints{4, 5}), Sum([]float64{1.5, 2.25}))
	fmt.Println(MaxNum([]Celsius{12.5, 30, -4}), MaxNum([]int64{-3, -9}))
	fmt.Println(IsSorted([]string{"a", "b", "c"}), IsSorted([]int{2, 1}))
	fmt.Println(Count([]string{"go", "gbc", "go"}, "go"), Count(Ints{1, 2, 1, 1}, 1))
	fmt.Println(Total(Scores{"ann": 3, "bob": 4}), Total(map[int]float64{1: 0.5, 2: 0.25}))
	fmt.Println(SumBoth([]int{1, 2}, []int{10}), SumBoth(Ints{5}, Ints{6}))
}
