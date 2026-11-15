//go:build ignore

package main

import "fmt"

// M21 (docs/design/0023-generics.md): monomorphized generic code. Generic
// heapsort, map/filter/reduce and a generic vector type, instantiated for
// int, float64 and a named type. Same source for GBC and Go (Go uses GC
// shape stenciling with dictionaries; GBC specializes every instance).

type Number interface {
	~int | ~int64 | ~float64
}

type Score int64

func siftDown[T Number](xs []T, i, n int) []T {
	for {
		c := 2*i + 1
		if c >= n {
			return xs
		}
		if c+1 < n && xs[c+1] > xs[c] {
			c++
		}
		if xs[i] >= xs[c] {
			return xs
		}
		xs[i], xs[c] = xs[c], xs[i]
		i = c
	}
}

func HeapSort[T Number](xs []T) []T {
	n := len(xs)
	for i := n/2 - 1; i >= 0; i-- {
		xs = siftDown(xs, i, n)
	}
	for end := n - 1; end > 0; end-- {
		xs[0], xs[end] = xs[end], xs[0]
		xs = siftDown(xs, 0, end)
	}
	return xs
}

func Map[T, U Number](xs []T, f func(T) U) []U {
	out := make([]U, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func Filter[T Number](xs []T, keep func(T) bool) []T {
	var out []T
	for _, x := range xs {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

func Reduce[T, A Number](xs []T, init A, f func(A, T) A) A {
	acc := init
	for _, x := range xs {
		acc = f(acc, x)
	}
	return acc
}

type Vec[T Number] struct{ X, Y, Z T }

func (a Vec[T]) Add(b Vec[T]) Vec[T] { return Vec[T]{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec[T]) Scale(k T) Vec[T]    { return Vec[T]{a.X * k, a.Y * k, a.Z * k} }
func (a Vec[T]) Dot(b Vec[T]) T      { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }

func gen[T Number](n int, seed uint64, scale T) []T {
	xs := make([]T, n)
	for i := range xs {
		seed = seed*6364136223846793005 + 1442695040888963407
		xs[i] = T(int64(seed>>33)%1000000) * scale
	}
	return xs
}

func vecs[T Number](n int) T {
	acc := Vec[T]{}
	v := Vec[T]{1, 2, 3}
	for i := 0; i < n; i++ {
		acc = acc.Add(v.Scale(T(i % 7)))
	}
	return acc.Dot(Vec[T]{1, 1, 1})
}

func main() {
	const n = 1000000
	a := HeapSort(gen[int](n, 1, 1))
	b := HeapSort(gen[float64](n, 2, 0.5))
	c := HeapSort(gen[Score](n, 3, 2))
	fmt.Println(a[0], a[n-1], b[0], b[n-1], c[0], c[n-1])
	ev := Filter(a, func(x int) bool { return x%2 == 0 })
	sq := Map(ev, func(x int) float64 { return float64(x) / 1000 })
	fmt.Printf("%d %.3f\n", len(sq), Reduce(sq, 0.0, func(acc float64, x float64) float64 { return acc + x }))
	fmt.Println(vecs[int](5000000), vecs[float64](5000000))
}
