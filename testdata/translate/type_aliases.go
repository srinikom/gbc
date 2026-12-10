package main

// Type aliases (docs/design/0072-translator-corpus-gaps-4.md decision 6):
// every use is written as the target and the declarations are removed;
// an import only an alias used goes, one a target needs is kept.

import (
	"cmp"
	"fmt"
	"io"
	"strings"
)

type point struct{ x, y int }

func (p point) sum() int { return p.x + p.y }

type (
	P       = point
	Points  = []P
	Ordered = cmp.Ordered
	Builder = strings.Builder
)

type pair[T any] struct{ a, b T }

type stream = io.ReadWriter // never used: io goes with it

type Pr[T any] = pair[T]

func (p *P) scale(k int) { p.x, p.y = p.x*k, p.y*k }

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
	for i := range ps {
		ps[i].scale(2)
		s += ps[i].sum()
	}
	return s
}

func main() {
	ps := Points{{1, 2}, P{3, 4}}
	fmt.Println(total(ps), biggest([]int{4, 8, 1}))
	var b Builder
	b.WriteString("ok")
	fmt.Println(b.String(), Pr[int]{5, 6}.a)
}
