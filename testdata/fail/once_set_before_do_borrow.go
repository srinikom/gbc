package main

// A write of a once-guarded field through an exclusive borrow (0072
// decision 1d) needs that borrow: a goroutine setting the field while
// the owner is used elsewhere, and a borrow of the field held across a
// call that may run Do, are rejected.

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
}

func (c *Client) Set(h int) {
	c.tileHeight = h
}

func (c *Client) Height() int {
	c.init()
	return c.tileHeight
}

func sharedSet(c *Client) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.Set(3)
	}()
	fmt.Println(c.Height()) // ERROR move "c is used after it was moved"
	wg.Wait()
}

func held(c *Client) {
	p := &c.tileHeight
	c.init() // ERROR borrow "cannot borrow *c as shared because it is also borrowed as mutable"
	*p = 3
}

func main() {
	c := &Client{}
	c.Set(4)
	sharedSet(c)
	held(&Client{})
}
