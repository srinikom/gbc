// gocompat
package main

// %T of a program in Go syntax prints Go's spelling of the types the
// translator inferred (docs/design/0024-go-compat-gaps.md decision 2):
// a borrowed pointer (ref, mut) is *T, a slice parameter inferred as a
// view is []T, a closure parameter is func(...).

import "fmt"

type P struct{ X int }

func show(p *P) {
	fmt.Printf("%T %d\n", p, p.X)
}

func bump(p *P) {
	p.X++
	fmt.Printf("%T\n", p)
}

func sum(xs []int) int {
	fmt.Printf("%T\n", xs)
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

func scale(xs []int, k int) {
	fmt.Printf("%T\n", xs)
	for i := range xs {
		xs[i] *= k
	}
}

func names(ps []*P) {
	fmt.Printf("%T %T\n", ps, ps[0])
}

func apply(f func(int) int, v int) int {
	fmt.Printf("%T\n", f)
	return f(v)
}

func main() {
	p := P{1}
	fmt.Printf("%T %T\n", p, &p)
	q := &p
	fmt.Printf("%T\n", q)
	show(&p)
	bump(&p)
	b := &P{X: 7}
	fmt.Printf("%T %v\n", b, b.X)
	xs := []int{1, 2, 3}
	fmt.Println(sum(xs))
	scale(xs, 2)
	fmt.Printf("%T %v\n", xs, xs)
	ps := []*P{{X: 1}, {X: 2}}
	fmt.Printf("%T\n", ps)
	names(ps)
	fmt.Printf("%T %T\n", ps[0], &ps)
	m := map[string][]*P{"a": ps}
	fmt.Printf("%T\n", m)
	fmt.Println(apply(func(v int) int { return v * 3 }, 2))
	fmt.Printf("%5T|%-8T|\n", 1, &p)
}
