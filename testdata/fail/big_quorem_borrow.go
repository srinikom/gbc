package main

// QuoRem and DivMod return two pointers, each borrowing both z and r
// (M73, docs/design/0070-math-big.md decision 6: //gbc:result
// borrows(z, r)): while either result is used, neither z nor r can be
// used directly.

import (
	"fmt"
	"math/big"
)

func main() {
	a, b := big.NewInt(17), big.NewInt(5)
	z, r := new(big.Int), new(big.Int)
	q, m := z.QuoRem(a, b, r)
	fmt.Println(r) // ERROR borrow "cannot use r because it is mutably borrowed"
	fmt.Println(q, m)
	d, n := z.DivMod(a, b, r)
	z.SetInt64(1) // ERROR borrow "cannot borrow *z as mutable more than once at a time"
	fmt.Println(d, n)
}
