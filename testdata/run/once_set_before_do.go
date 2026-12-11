// gocompat

// A write of a once-guarded field through an exclusive borrow of its
// owner, before or after Do (docs/design/0072-translator-corpus-gaps-4.md
// decision 1d, x/mod/sumdb's SetTileHeight): the setter's accesses of
// the group go through GetMut, so a setter called before the first Do
// changes what Do sees, the default is kept when it is not called, and
// the program's own guard panics after Lookup or on a second call, as
// in Go.
package main

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

type Client struct {
	name       string
	didLookup  atomic.Uint32
	initOnce   sync.Once
	initErr    error
	tileHeight int
	tiles      []string
}

func NewClient(name string) *Client {
	return &Client{name: name}
}

func (c *Client) init() {
	c.initOnce.Do(c.initWork)
}

func (c *Client) initWork() {
	if c.tileHeight == 0 {
		c.tileHeight = 8
	}
	if strings.HasPrefix(c.name, "bad") {
		c.initErr = fmt.Errorf("bad client %s", c.name)
		return
	}
	for i := 0; i < 2; i++ {
		c.tiles = append(c.tiles, fmt.Sprintf("%s/%d/%d", c.name, c.tileHeight, i))
	}
}

func (c *Client) SetTileHeight(height int) {
	if c.didLookup.Load() != 0 {
		panic("SetTileHeight used after Lookup")
	}
	if height <= 0 {
		panic("invalid call to SetTileHeight")
	}
	if c.tileHeight != 0 {
		panic("multiple calls to SetTileHeight")
	}
	c.tileHeight = height
}

func (c *Client) Lookup(i int) {
	c.didLookup.Store(1)
	c.init()
	if c.initErr != nil {
		fmt.Println("error:", c.initErr.Error())
		return
	}
	fmt.Println(c.tiles[i], len(c.tiles))
}

func try(f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("panic:", r)
		}
	}()
	f()
}

func main() {
	a := NewClient("a")
	a.Lookup(1)
	b := NewClient("b")
	b.SetTileHeight(4)
	b.Lookup(0)
	b.Lookup(1)
	try(func() { b.SetTileHeight(5) })
	c := NewClient("c")
	c.SetTileHeight(2)
	try(func() { c.SetTileHeight(3) })
	c.Lookup(0)
	d := NewClient("bad")
	d.SetTileHeight(16)
	d.Lookup(0)
}
