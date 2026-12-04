//go:build gbc

package main

// The unsafe neighbours of run/guard_release_reassign.go: a guard that is
// not released, or released on only one path, still borrows the guarded
// variable when it is reassigned (its Drop at scope end would release a
// borrow of the old value).

import "fmt"

func main() {
	c := cell(1)
	g := c.BorrowMut()
	*g = 2
	c = cell(3) // ERROR borrow "cannot assign to c because it is borrowed"
	fmt.Println(*c.Borrow())

	d := cell(1)
	h := d.BorrowMut()
	if len("ab") > 1 {
		h.Release()
	}
	d = cell(3) // ERROR borrow "cannot assign to d because it is borrowed"
	fmt.Println(*d.Borrow())

	e := cell(1)
	k := e.BorrowMut()
	k.Release()
	*k = 5 // ERROR move "use of moved value: k"
}
