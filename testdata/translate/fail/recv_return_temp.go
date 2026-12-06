// Receiver-returning methods (M73, docs/design/0070-math-big.md
// decision 2): a temporary receiver is bound to a variable only in
// x := ..., var x = ..., x = ... and return; elsewhere the result
// borrows a temporary dropped at the end of the statement.
package main

import "fmt"

type Int struct{ abs []uint }

func (z *Int) SetInt64(v int64) *Int {
	z.abs = []uint{uint(v)}
	return z
}

type Holder struct{ v *Int }

func main() {
	var xs []*Int
	xs = append(xs, new(Int).SetInt64(5)) // CANNOT "bind new(Int) to a variable first"
	h := Holder{v: new(Int).SetInt64(6)}  // CANNOT "bind new(Int) to a variable first"
	fmt.Println(len(xs), h.v.abs)
}
