//go:build gbc

package main

// mutex[T].LockChecked (M48 T9) gives the same exclusive guard as Lock:
// the mutex cannot be reassigned or moved while the guard lives.

import "fmt"

func main() {
	m := mutex(1)
	g := m.LockChecked()
	*g = 2
	m = mutex(3) // ERROR borrow "cannot assign to m because it is borrowed"
	fmt.Println(*g)

	n := mutex(1)
	h := n.LockChecked()
	k := n // ERROR borrow "cannot move out of n because it is borrowed"
	*h = 2
	fmt.Println(*k.Lock())
}
