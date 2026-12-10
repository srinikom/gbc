// Copies of values of a type parameter constrained by any: Go copies
// them, GBC only moves them unless the parameter is copyable, so the
// translator constrains exactly those parameters with copyable (on the
// declaration, also for a method's receiver type parameters and for one
// name of a grouped [K, V any]); a parameter only zero-initialized
// (Zero's var z T) gets zeroable instead (0072 decision 9).
package main

import "fmt"

func Dup[T any](x T) (T, T) { return x, x }

func Zero[T any]() T {
	var z T
	return z
}

type Pair[K, V any] struct {
	k K
	v V
}

func (p *Pair[K, V]) Swap(v V) V {
	old := p.v
	p.v = v
	return old
}

func Last[T any](xs []T) T { return xs[len(xs)-1] }

func main() {
	a, b := Dup(3)
	fmt.Println(a, b, Zero[float64]())
	p := Pair[string, int]{k: "n", v: 1}
	fmt.Println(p.Swap(2), p.v, p.k)
	fmt.Println(Last([]int{4, 5, 6}))
}
