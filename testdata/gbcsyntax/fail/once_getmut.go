//go:build gbc

package main

// once[T].GetMut() needs an exclusive borrow of the cell (0072 decision
// 1d): not through a shared reference, not while a Do may run on it or
// a Get reference to its value lives.

import "fmt"

type Client struct {
	o once[ClientOnce]
}

type ClientOnce struct {
	height int
}

func (c ref[Client]) Set(h int) {
	c.o.GetMut().height = h // ERROR mutability "cannot borrow c.o as mutable, as it is behind a shared reference"
}

func held(c mut[Client]) {
	p := c.o.GetMut()
	c.o.Do(func(g mut[ClientOnce]) { g.height = 1 }) // ERROR borrow "cannot use c.o because it is mutably borrowed"
	p.height = 2
}

func reader(c mut[Client]) {
	r := c.o.Get()
	c.o.GetMut().height = 3 // ERROR borrow "cannot borrow c.o as mutable because it is also borrowed as shared"
	fmt.Println(r.height)
}

func main() {
	c := Client{}
	held(mut(c))
	reader(mut(c))
	c.Set(1)
}
