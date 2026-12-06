//go:build gbc

package main

// Arguments that are the receiver (docs/design/0070-math-big.md
// decision 1): the copy is the translator's; in GBC syntax the borrow
// rule is unchanged, and the program writes the copy itself
// (t := clone(*z); z.Add(&t, x)).

import "fmt"

type Int struct{ abs []uint }

func (z mut[Int]) Add(x ref[Int], y ref[Int]) {
	z.abs = append(clone(x.abs), y.abs...)
}

func main() {
	z := &Int{abs: []uint{1}}
	x := &Int{abs: []uint{2}}
	z.Add(&*z, &*x) // ERROR borrow "cannot borrow *z as mutable because it is also borrowed as shared"
	t := clone(*z)
	z.Add(&t, &*x)
	fmt.Println(z.abs)
}
