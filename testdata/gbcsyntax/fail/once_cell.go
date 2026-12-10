//go:build gbc

package main

// once[T] and sync.Once (docs/design/0072-translator-corpus-gaps-4.md
// decision 1): the value is written only through the mut[T] Do gives
// its function; Get's reference is shared and keeps the cell borrowed;
// a once cell holds no references and is not copied; Peek's reference
// (the value or a static zero value) borrows the cell as Get's does (borrow errors;
// once_cell_types.go has the type errors).

import (
	"fmt"
)

type Val struct{ n int }

type Holder struct {
	o once[Val]
	k int
}

func borrows() {
	var o once[Val]
	o.Do(func(g mut[Val]) { g.n = 1 })
	o.Get().n = 2 // ERROR mutability "cannot assign to temporary value, which is behind a shared reference"
	r := o.Get()
	o2 := o // ERROR borrow "cannot move out of o because it is borrowed"
	fmt.Println(r.n, o2.Get().n)
	h := Holder{}
	h.o.Do(func(g mut[Val]) { h.k = 5; g.n = h.k }) // ERROR borrow "cannot use h.o because it is mutably borrowed"
	q := h.o.Get()
	h = Holder{} // ERROR borrow "cannot assign to h because it is borrowed"
	fmt.Println(q.n)
	var z once[Val]
	z.Peek().n = 1 // ERROR mutability "cannot assign to temporary value, which is behind a shared reference"
	pz := z.Peek()
	z2 := z // ERROR borrow "cannot move out of z because it is borrowed"
	fmt.Println(pz.n, z2.Get().n)
}

func main() { borrows() }
