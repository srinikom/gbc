// Borrow directives on generic declarations, misused (M59,
// docs/design/0045-generic-and-map-borrows.md decisions 1-3).
package main

import "fmt"

//gbc:borrows T v // CANNOT "//gbc:borrows T v: lifetime T is also a type parameter of Clash: rename one"
type Clash[T any] struct {
	a []T //gbc:lifetime T
	b []T //gbc:lifetime v
}

//gbc:borrows k v // CANNOT "//gbc:borrows k v: lifetime k is also a parameter of NewPair: rename one"
type Pair[K any] struct {
	a []K //gbc:lifetime k
	b []K //gbc:lifetime v
}

func NewPair[k any](x, y []k) *Pair[k] { return &Pair[k]{a: x, b: y} }

//gbc:result borrows(x)
func Pick[T any](x, y *T) *T {
	return y // CANNOT "y is not data of x (//gbc:result borrows(x))"
}

type Box[T any] struct{ v T }

//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s: s} }

//gbc:borrows
type Tok struct{ src []byte }

func main() {
	src := []byte("x")
	b := Box[Tok]{v: Tok{src: src[:]}} // CANNOT "Tok borrows and cannot be used as a type here"
	fmt.Println(len(b.v.src))
	var held Box[Iter[int]] // CANNOT "Iter borrows and cannot be used as a type here"
	fmt.Println(held.v.i)
	xs := []int{1}
	it := NewIter(xs)
	fmt.Println(it.i)
	c := Clash[int]{a: xs, b: xs}
	p := NewPair(xs, xs)
	n, m := 1, 2
	fmt.Println(len(c.a), len(p.a), *Pick(&n, &m))
}
