package main

// Helpers of a Do function get the group as a shared parameter (0072,
// M94 T24): one called where no Do on the same variable dominates the
// call, one writing a group field (it has only the shared group), one
// used as a method value, and one that starts Do on the same Once while
// called from the Do function (Go deadlocks) are rejected.

import (
	"fmt"
	"sync"
)

type Client struct {
	initOnce sync.Once
	name     string
	height   int
}

func (c *Client) init() {
	c.initOnce.Do(c.initWork)
}

func (c *Client) initWork() {
	c.name = "k"
	c.height = 8
	c.describe()
	c.grow()
	c.reinit() // ERROR translate "c.reinit calls c.initOnce.Do, from the function passed to c.initOnce.Do"
}

func (c *Client) describe() string {
	return fmt.Sprint(c.name, c.height)
}

func (c *Client) grow() {
	c.height++ // ERROR translate "c.height is set once by c.initOnce.Do: it cannot be changed outside the function passed to Do"
}

func (c *Client) reinit() {
	c.init()
	fmt.Println(c.describe())
}

func (c *Client) Early() string {
	return c.describe() // ERROR translate "c.describe uses c.name, c.height, which c.initOnce.Do sets, and is called from the function passed to Do: call it only there or after c.initOnce.Do(...)"
}

func (c *Client) Later() func() string {
	c.init()
	return c.describe // ERROR translate "c.describe uses c.name, c.height, which c.initOnce.Do sets, and is called from the function passed to Do: call it directly"
}

func main() {
	c := &Client{}
	fmt.Println(c.Early(), c.Later()())
}
