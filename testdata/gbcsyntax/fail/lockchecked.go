//go:build gbc

package main

// mutex[T].LockChecked (M48 T9) exists on mutex only (the borrow rules
// of its guard: lockchecked_borrow.go).

import "fmt"

func main() {
	rw := rwmutex(1)
	r := rw.LockChecked() // ERROR type "rw.LockChecked undefined (type rwmutex[int] has methods Lock and RLock"
	fmt.Println(r)

	c := cell(1)
	b := c.LockChecked() // ERROR type "c.LockChecked undefined (type cell[int] has methods Borrow and BorrowMut)"
	fmt.Println(b)
}
