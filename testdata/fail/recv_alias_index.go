package main

// Arguments that are the receiver (M73, docs/design/0070-math-big.md
// decision 1): the translator copies only an argument naming the same
// local variable or field path as the receiver. Through an index the
// translator does not look; GBC's borrow checker sees a mutable and a
// shared borrow it cannot prove distinct and rejects the call.

import "fmt"

type Int struct{ abs []uint }

func (z *Int) Add(x, y *Int) {
	r := make([]uint, max(len(x.abs), len(y.abs)))
	for i := range r {
		if i < len(x.abs) {
			r[i] += x.abs[i]
		}
		if i < len(y.abs) {
			r[i] += y.abs[i]
		}
	}
	z.abs = r
}

type Vec struct{ xs []Int }

func main() {
	xs := []Int{{abs: []uint{1}}, {abs: []uint{2}}}
	y := &Int{abs: []uint{3}}
	i, j := 0, 1
	xs[i].Add(&xs[i], y) // ERROR borrow "cannot borrow xs[_] as mutable because it is also borrowed as shared"
	xs[i].Add(&xs[j], y) // ERROR borrow "cannot borrow xs[_] as mutable because it is also borrowed as shared"
	v := &Vec{xs: xs}
	v.xs[0].Add(&v.xs[1], y) // ERROR borrow "cannot borrow v.xs[_] as mutable because it is also borrowed as shared"
	fmt.Println(v.xs[0].abs, v.xs[1].abs)
}
