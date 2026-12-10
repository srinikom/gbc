// *store.Store is an arc handle (//gbc:shared arc, 0076 decision 8):
// a write through it is the checker's error.
package main

import (
	"fmt"

	"example.com/sharedarc/store"
)

func main() {
	a := store.New("a")
	b := a
	a.Add()
	store.Rename(a, "b")
	fmt.Println(a.Name(), b.Name())
}
