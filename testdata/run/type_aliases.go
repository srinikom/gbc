// gocompat
package main

// Type aliases, uintptr and constraint interfaces in unions
// (docs/design/0072-translator-corpus-gaps-4.md decision 6, M94 T6):
// an alias is another name for its target (generic aliases included),
// uintptr is an unsigned integer type, and a union of constraint
// interfaces is the union of their type sets.

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

type point struct{ x, y int }

func (p point) sum() int { return p.x + p.y }

type P = point

// a method declared through the alias belongs to point
func (p *P) scale(k int) { p.x, p.y = p.x*k, p.y*k }

type pair[T any] struct{ a, b T }

func (p pair[T]) first() T { return p.a }

type IntPair = pair[int]   // an alias of a generic instance
type Pr[T any] = pair[T]   // a generic alias
type Points = []P          // an alias inside an alias
type Index = map[string]P  // a map of an alias
type Wait = time.Duration  // an alias of a library type
type Ordered = cmp.Ordered // an alias of a constraint

type names struct{ list []string }

type Names = names // an alias of a type that owns memory

func (n *Names) add(s string) { n.list = append(n.list, s) }

func biggest[T Ordered](xs []T) T {
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func total(ps Points) int {
	s := 0
	for _, p := range ps {
		s += p.sum()
	}
	return s
}

type Signed interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}
type Unsigned interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}
type Integer interface{ Signed | Unsigned }

func Sum[T Integer](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

type handle uintptr

func main() {
	var p P = P{1, 2}
	p.scale(3)
	fmt.Println(p.sum(), p)
	fmt.Printf("%T %v\n", p, p)

	q := IntPair{3, 4}
	fmt.Println(q.first())
	r := Pr[float64]{1.5, 2.5}
	fmt.Println(r.first())

	ps := Points{{1, 1}, {2, 2}}
	ps = append(ps, P{3, 3})
	fmt.Println(total(ps), len(ps))
	idx := Index{"a": {5, 6}}
	fmt.Println(idx["a"].sum())

	var w Wait = 1500 * time.Millisecond
	fmt.Println(w)

	var n Names
	n.add("x")
	n.add("y")
	fmt.Println(strings.Join(n.list, ","))

	fmt.Println(biggest([]int{3, 9, 2}), biggest([]string{"b", "c", "a"}))

	type local = []int // a local alias
	var l local = local{4, 5}
	fmt.Println(len(l), l)

	fmt.Println(Sum([]int{1, 2, 3}), Sum([]uint8{4, 5}), Sum([]uintptr{7, 8}), Sum([]int8{-1, -2}))

	var u uintptr = 1 << 40
	u += 3
	h := handle(u >> 20)
	fmt.Println(u, h, u%7, u > 1000)
	fmt.Printf("%T %T %d %x\n", u, h, u, uintptr(255))
	m := map[uintptr]string{1: "one", 2: "two"}
	fmt.Println(m[2], len(m))
}
