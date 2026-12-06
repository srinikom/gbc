// Nil comparisons that stay rejected (0043 decision 4): pointer fields
// of a struct that would borrow where a nil can reach the field (set to
// nil, left unset, a pointer variable stored). Pointer receivers and
// parameters compared with nil are nil-able references since M87 (0058;
// run/nil_receivers.go, fail/nil_receivers.go).
package main

import "fmt"

type cfg struct{ n int }

type setNil struct{ c *cfg }

type unset struct {
	c *cfg
	d *cfg
}

func main() {
	x := cfg{1}
	s := setNil{c: &x} // CANNOT "setNil.c both owns and borrows"
	s.c = nil
	if s.c != nil {
		fmt.Println(s.c.n)
	}
	u := unset{c: &x} // CANNOT "unset literal leaves d unset"
	if u.d == nil {
		fmt.Println(u.c.n)
	}
}
