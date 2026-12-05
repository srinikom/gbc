package main

// Borrow directives on generic declarations (M59,
// docs/design/0045-generic-and-map-borrows.md): the elements of a
// generic //gbc:borrows iterator and the result of a generic
// //gbc:result function keep their sources borrowed in every instance.
// Escapes of such a borrow into owned storage, and borrowing structs as
// type arguments: generic_borrows_types.go.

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

//gbc:param xs=own
func consume(xs []string) int { return len(xs) }

func sourceWritten() {
	ys := []int{1, 2}
	it := NewIter(ys)
	a, _ := it.Next()
	ys[0] = 5 // ERROR borrow "cannot assign to ys[_] because it is borrowed"
	fmt.Println(*a)
}

func sourceGrown() {
	ys := []string{"a", "b"}
	it := NewIter(ys)
	a, _ := it.Next()
	ys = append(ys, "c") // ERROR borrow "cannot assign to ys because it is borrowed"
	fmt.Println(*a, len(ys))
}

func sourceMoved() {
	ys := []string{"a", "b"}
	it := NewIter(ys)
	a, _ := it.Next()
	fmt.Println(consume(ys)) // ERROR borrow "cannot move out of ys because it is borrowed"
	fmt.Println(*a)
}

func keySourceWritten() {
	names := []string{"ada", "bob"}
	ages := []int{36, 41}
	p := NewPair(names, ages)
	k := p.Key(0)
	ages[0] = 37
	names[0] = "eve" // ERROR borrow "cannot assign to names[_] because it is borrowed"
	fmt.Println(*k)
}

func resultSourceWritten() {
	n, m := 1, 2
	r := Larger(&n, &m)
	m = 4
	n = 3 // ERROR borrow "cannot assign to n because it is borrowed"
	fmt.Println(*r)
}

func resultSourceString() {
	s1, s2 := "pear", "apple"
	r := Larger(&s1, &s2)
	s1 = "fig" // ERROR borrow "cannot assign to s1 because it is borrowed"
	fmt.Println(*r)
}

func main() {
	sourceWritten()
	sourceGrown()
	sourceMoved()
	keySourceWritten()
	resultSourceWritten()
	resultSourceString()
}
