package main

// Borrow directives on generic declarations (M59,
// docs/design/0045-generic-and-map-borrows.md decisions 1-4): the
// lifetimes of a //gbc:borrows generic struct, of its generic
// constructor and of a generic //gbc:result function follow the type
// parameters; Go callers never name them.

import (
	"cmp"
	"fmt"
)

//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s: s} }

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

// Pair borrows its keys and its values for two lifetimes.
//
//gbc:borrows k v
type Pair[K any, V any] struct {
	keys []K //gbc:lifetime k
	vals []V //gbc:lifetime v
}

func NewPair[K any, V any](keys []K, vals []V) *Pair[K, V] {
	return &Pair[K, V]{keys: keys, vals: vals}
}

func (p *Pair[K, V]) Key(i int) *K { return &p.keys[i] }

//gbc:result borrows(x)
func Larger[T cmp.Ordered](x, y *T) *T {
	if *x >= *y {
		return x
	}
	return x
}

//gbc:result borrows(xs)
func Last[T any](xs []T) *T { return &xs[len(xs)-1] }

func main() {
	xs := []int{1, 2, 3}
	it := NewIter(xs)
	a, _ := it.Next()
	b, _ := it.Next()
	fmt.Println(*a, *b)

	names := []string{"ada", "bob"}
	ages := []int{36, 41}
	p := NewPair(names, ages)
	k := p.Key(1)
	ages[1] = 42 // k borrows names only
	fmt.Println(*k, ages)

	n, m := 7, 9
	r := Larger(&n, &m)
	m = 20 // r borrows n only
	fmt.Println(*r, m)
	ws := []string{"x", "y"}
	fmt.Println(*Last(ws), *Larger[int](&m, &n))
}
