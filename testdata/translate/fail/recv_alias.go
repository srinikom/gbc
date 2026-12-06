// Arguments that are the receiver (M73, docs/design/0070-math-big.md
// decision 1): the translator copies them before the statement, which
// is exact only when nothing in the statement runs before the call that
// could change the receiver, and only for types clone accepts.
package main

import "fmt"

type Int struct{ abs []uint }

func (z *Int) Add(x, y *Int) *Int {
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
	return z
}

func (z *Int) Grew(x *Int) bool {
	n := len(z.abs)
	z.Add(x, x)
	return len(z.abs) > n
}

func size(z *Int) int { return len(z.abs) }

func (z *Int) Size() int { return len(z.abs) }

// Chan cannot be copied: its channel is a handle.
type Chan struct {
	ch chan int
	n  int
}

func (c *Chan) Merge(o *Chan) { c.n += o.n }

func main() {
	z := &Int{abs: []uint{1}}
	x := &Int{abs: []uint{2}}
	for i := 0; i < 2; z.Add(z, x) { // CANNOT "z is both the receiver and an argument of Add; GBC copies the argument before the statement, which is only exact when the call is the statement's first effect (a for loop's post statement; move the call into its own statement)"
		i++
	}
	if len(z.abs) > 5 {
		fmt.Println("big")
	} else if z.Grew(z) { // CANNOT "z is both the receiver and an argument of Grew; GBC copies the argument before the statement, which is only exact when the call is the statement's first effect (an else-if condition; move the call into its own statement)"
		fmt.Println("grew")
	}
	n := size(z) + z.Add(z, x).Size() // CANNOT "(size runs before it; move the call into its own statement)"
	c := &Chan{ch: make(chan int), n: 1}
	c.Merge(c) // CANNOT "c is both the receiver and an argument of Merge, and main.Chan cannot be copied"
	fmt.Println(n, c.n, z.abs)
}
