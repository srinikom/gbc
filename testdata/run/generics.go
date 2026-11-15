// gocompat
package main

import (
	"cmp"
	"fmt"
)

// Generics (docs/design/0023-generics.md): generic functions and types,
// constraints with type sets, comparable, methods, inference, explicit
// instantiation, recursion and nested instantiation.

type Number interface {
	~int | ~int64 | ~float64
}

type Celsius float64

type ID int

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func Max[T cmp.Ordered](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func Index[T comparable](xs []T, x T) int {
	for i := range xs {
		if xs[i] == x {
			return i
		}
	}
	return -1
}

func Map[T, U Number](xs []T, f func(T) U) []U {
	var out []U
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

func Scale[T Number](xs []T, k T) []T {
	for i := range xs {
		xs[i] *= k
	}
	return xs
}

// Pow is recursive; Square instantiates it.
func Pow[T Number](x T, n int) T {
	if n == 0 {
		return 1
	}
	return x * Pow(x, n-1)
}

func Square[T Number](x T) T { return Pow(x, 2) }

type Pair[K ~int | ~int64, V Number] struct {
	Key K
	Val V
}

func (p Pair[K, V]) Double() Pair[K, V] {
	return Pair[K, V]{p.Key, p.Val * 2}
}

func MakePair[K ~int | ~int64, V Number](k K, v V) Pair[K, V] {
	return Pair[K, V]{k, v}
}

// An embedded instance is a field named Pair; its fields and methods are
// promoted.
type Labeled struct {
	Pair[int, float64]
	Name string
}

type Vec[T Number] struct {
	X, Y T
}

func (v Vec[T]) Add(w Vec[T]) Vec[T] { return Vec[T]{v.X + w.X, v.Y + w.Y} }

func (v Vec[T]) Dot(w Vec[T]) T { return v.X*w.X + v.Y*w.Y }

type Grid[T Number] struct {
	cells []T
	w     int
}

func NewGrid[T Number](w, h int) Grid[T] {
	return Grid[T]{make([]T, w*h), w}
}

func (g Grid[T]) Total() T { return Sum(g.cells) }

type Matrix Vec[int64]

type Stringer interface{ String() string }

type Tag[T Number] struct{ v T }

func (t Tag[T]) String() string { return fmt.Sprintf("tag(%v)", t.v) }

func Show[T Stringer](xs []T) {
	for i := range xs {
		fmt.Println(xs[i].String())
	}
}

func main() {
	fmt.Println(Sum([]int{1, 2, 3}), Sum([]float64{1.5, 2.25}))
	fmt.Println(Sum([]Celsius{20, 21.5}), Sum([]ID{4, 5}))
	fmt.Println(Max(3, 7), Max(2.5, 1), Max(1, 2.5), Max[int64](9, 4))
	fmt.Println(Max("pear", "apple"), cmp.Compare(2, 3), cmp.Less(1.5, 0.5))
	fmt.Println(Index([]string{"a", "b", "c"}, "c"), Index([]bool{true}, false), Index([]int{5, 6}, 6))
	sq := Map([]int{1, 2, 3}, func(x int) float64 { return float64(x) / 2 })
	fmt.Println(sq)
	ev := Filter([]int{1, 2, 3, 4, 5, 6}, func(x int) bool { return x%2 == 0 })
	fmt.Println(ev)
	total := Reduce([]int{1, 2, 3, 4}, 0.5, func(a float64, x int) float64 { return a + float64(x) })
	fmt.Println(total)
	xs := []float64{1, 2, 3}
	xs = Scale(xs, 1.5)
	fmt.Println(xs)
	fmt.Println(Pow(2, 10), Square(1.5), Square[ID](7))
	p := MakePair(7, 21)
	fmt.Println(p.Double().Val, p.Key)
	q := Pair[int, float64]{Key: 1, Val: 0.25}
	fmt.Printf("%v %+v\n", q, q.Double())
	l := Labeled{q, "lbl"}
	fmt.Printf("%+v %v %v\n", l, l.Val, l.Pair.Key)
	fmt.Println(l.Double().Val)
	v := Vec[int]{1, 2}.Add(Vec[int]{3, 4})
	fmt.Println(v, v.Dot(Vec[int]{1, 1}))
	g := NewGrid[float64](2, 2)
	g.cells[3] = 2.5
	fmt.Println(len(g.cells))
	fmt.Println(g.Total())
	m := Matrix{3, 4}
	fmt.Println(m.X * m.Y)
	Show([]Tag[int]{{1}, {2}})
	var s Stringer = &Tag[float64]{0.5}
	fmt.Println(s.String())
}
