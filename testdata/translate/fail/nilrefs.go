// Nil comparisons that stay rejected (0043 decision 4): a pointer
// receiver (Go calls a method on a nil pointer, GBC panics borrowing it),
// and pointer fields of a struct that would borrow where a nil can reach
// the field (set to nil, left unset, a pointer variable stored)
// (nilarg.go: nil passed for a parameter compared with nil).
package main

import "fmt"

type Token struct{ kind int }

func (a *Token) Equal(b *Token) bool {
	if a == nil { // CANNOT "the receiver a is compared with nil"
		return false
	}
	return b != nil && a.kind == b.kind
}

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
	t := &Token{1}
	fmt.Println(t.Equal(t))
}
