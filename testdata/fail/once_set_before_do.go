package main

// A write of a once-guarded field outside Do is accepted only through
// an exclusive borrow of its owner in a declared function (0072
// decision 1d): a write from a goroutine literal, or in a function the
// Do function calls, keeps the error.

import (
	"fmt"
	"sync"
)

type Client struct {
	initOnce   sync.Once
	tileHeight int
}

func (c *Client) init() {
	c.initOnce.Do(c.initWork)
}

func (c *Client) initWork() {
	if c.tileHeight == 0 {
		c.tileHeight = 8
	}
	c.reset()
}

func (c *Client) reset() {
	c.tileHeight = 1 // ERROR translate "c.tileHeight is set once by c.initOnce.Do: it cannot be changed outside the function passed to Do"
}

func (c *Client) Height() int {
	c.init()
	return c.tileHeight
}

func shared(c *Client) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.tileHeight = 2 // ERROR translate "c.tileHeight is set once by c.initOnce.Do: it cannot be changed outside the function passed to Do"
	}()
	fmt.Println(c.Height())
	wg.Wait()
}

func main() {
	shared(&Client{})
}
