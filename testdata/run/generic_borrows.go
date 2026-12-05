// gocompat
package main

// Borrow directives on generic declarations (M59,
// docs/design/0045-generic-and-map-borrows.md decisions 1-4): a generic
// //gbc:borrows iterator whose elements stay valid while it advances, a
// generic pair with two named lifetimes, and generic //gbc:result
// functions borrowing only their first argument. Elements own strings
// and slices, so the leak check covers the normal return, the early
// return and the recovered panic.

import (
	"cmp"
	"fmt"
	"strings"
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

func (it *Iter[T]) Left() int { return len(it.s) - it.i }

//gbc:borrows k v
type Pair[K any, V any] struct {
	keys []K //gbc:lifetime k
	vals []V //gbc:lifetime v
}

func NewPair[K any, V any](keys []K, vals []V) *Pair[K, V] {
	return &Pair[K, V]{keys: keys, vals: vals}
}

func (p *Pair[K, V]) Key(i int) *K { return &p.keys[i] }

func (p *Pair[K, V]) Len() int { return len(p.keys) }

//gbc:result borrows(x)
func Larger[T cmp.Ordered](x, y *T) *T {
	if *x >= *y {
		return x
	}
	return x // only x's data: y may change while the result is used
}

//gbc:result borrows(xs)
func Last[T any](xs []T) *T { return &xs[len(xs)-1] }

type Word struct {
	text  string
	marks []int
}

func words() []Word {
	return []Word{{"own", []int{1}}, {"borrow", nil}, {"move", []int{2, 3}}}
}

// firstLong returns early from inside the iteration. (The words are
// its own: a constructor's argument that is a parameter would be
// inferred owned, a translator gap recorded in M59's progress.)
func firstLong(n int) string {
	ws := words()
	it := NewIter(ws)
	for {
		w, ok := it.Next()
		if !ok {
			return "none"
		}
		if len(w.text) >= n {
			return strings.ToUpper(w.text)
		}
	}
}

// lastMark panics when the word has no marks; the caller recovers.
func lastMark(w *Word) (m int, err string) {
	defer func() {
		if r := recover(); r != nil {
			err = "no marks"
		}
	}()
	return *Last(w.marks), ""
}

func main() {
	xs := []int{1, 2, 3}
	it := NewIter(xs)
	a, _ := it.Next()
	b, _ := it.Next()
	fmt.Println(*a, *b, it.Left())

	ws := words()
	wi := NewIter(ws)
	first, _ := wi.Next()
	second, _ := wi.Next()
	fmt.Println(first.text, second.text, wi.Left())
	fmt.Println(firstLong(5), firstLong(9))
	fmt.Println(lastMark(&ws[2]))
	fmt.Println(lastMark(&ws[1]))

	names := []string{"ada", "bob"}
	ages := []int{36, 41}
	p := NewPair(names, ages)
	fmt.Println(p.Len())
	k := p.Key(1)
	ages[1] = 42 // k borrows names only
	fmt.Println(*k, ages)

	n, m := 7, 9
	r := Larger(&n, &m)
	m = 20 // r borrows n only
	fmt.Println(*r, m)
	s1, s2 := "pear", "apple"
	rs := Larger(&s1, &s2)
	s2 = "fig"
	fmt.Println(*rs, s2, *Last(names), *Larger[int](&m, &n))
}
