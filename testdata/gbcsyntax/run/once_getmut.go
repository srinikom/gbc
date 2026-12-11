//go:build gbc

package main

// once[T].GetMut() (docs/design/0072-translator-corpus-gaps-4.md
// decision 1d): a mut[T] to the cell's value through an exclusive
// borrow of the cell, before or after Do, without synchronization (the
// borrow excludes a running Do and every reader). A value set before
// the first Do is what Do's function sees; one never set keeps Do's
// default; a write after Do is seen by the next Get.

import "fmt"

type Client struct {
	name string
	o    once[ClientOnce]
}

type ClientOnce struct {
	height int
	tiles  []string
}

func (c mut[Client]) SetHeight(h int) {
	if c.o.GetMut().height != 0 {
		panic("multiple calls")
	}
	c.o.GetMut().height = h
}

func (c ref[Client]) init() {
	c.o.Do(func(g mut[ClientOnce]) {
		if g.height == 0 {
			g.height = 8
		}
		g.tiles = append(g.tiles, fmt.Sprint("t", g.height))
	})
}

func (c ref[Client]) Height() int {
	c.init()
	return c.o.Get().height
}

func main() {
	a := Client{name: "a"}
	fmt.Println(a.Height())
	b := Client{name: "b"}
	b.SetHeight(4)
	fmt.Println(b.Height(), b.o.Get().tiles)
	b.o.GetMut().height = 5
	fmt.Println(b.o.Get().height)
	defer func() { fmt.Println("recovered:", recover()) }()
	b.SetHeight(6)
}

/* The equivalent Go program (its go run output is the golden):

package main

import (
	"fmt"
	"sync"
)

type Client struct {
	name   string
	o      sync.Once
	height int
	tiles  []string
}

func (c *Client) SetHeight(h int) {
	if c.height != 0 {
		panic("multiple calls")
	}
	c.height = h
}

func (c *Client) init() {
	c.o.Do(func() {
		if c.height == 0 {
			c.height = 8
		}
		c.tiles = append(c.tiles, fmt.Sprint("t", c.height))
	})
}

func (c *Client) Height() int {
	c.init()
	return c.height
}

func main() {
	a := Client{name: "a"}
	fmt.Println(a.Height())
	b := Client{name: "b"}
	b.SetHeight(4)
	fmt.Println(b.Height(), b.tiles)
	b.height = 5
	fmt.Println(b.height)
	defer func() { fmt.Println("recovered:", recover()) }()
	b.SetHeight(6)
}
*/
