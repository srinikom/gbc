// Package coll provides generic collections used from another package.
package coll

type Number interface {
	~int | ~int64 | ~float64
}

// Pair is a generic struct with exported fields.
type Pair[A, B Number] struct {
	First  A
	Second B
}

func (p Pair[A, B]) Swap() Pair[B, A] { return Pair[B, A]{p.Second, p.First} }

// Sum adds the elements of xs.
func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

// Max returns the largest of xs (helper unexported generic).
func Max[T Number](xs []T) T {
	m := xs[0]
	for _, x := range xs {
		m = max2(m, x)
	}
	return m
}

func max2[T Number](a, b T) T {
	if a > b {
		return a
	}
	return b
}

// Grid is a generic type with an unexported field (an array, so a Grid
// of numbers is copyable).
type Grid[T Number] struct {
	cells [16]T
	W     int
}

func NewGrid[T Number](w, h int) Grid[T] { return Grid[T]{W: w} }

func (g Grid[T]) At(x, y int) T { return g.cells[y*g.W+x] }

func (g Grid[T]) With(x, y int, v T) Grid[T] {
	g.cells[y*g.W+x] = v
	return g
}

// Firsts and Total infer their type parameters from a generic type of
// this package named unqualified in their signatures; the inference must
// resolve Pair here even when the call is in another package.
func Firsts[A, B Number](ps []Pair[A, B]) []A {
	var out []A
	for _, p := range ps {
		out = append(out, p.First)
	}
	return out
}

func Total[T Number](g Grid[T]) T {
	var s T
	for _, c := range g.cells {
		s += c
	}
	return s
}
