package main

// Helpers of a Do function (docs/design/0072-translator-corpus-gaps-4.md,
// M94 T24: x/mod/sumdb's mergeLatest): a method the Do function calls
// that reads the group on its receiver gets it as a ref[G] parameter,
// the Do function's own group inside Do, the caller's from another
// helper, and c.initOnce.Get() after a dominating Do.

import (
	"fmt"
	"strings"
	"sync"
)

type Client struct {
	initOnce sync.Once
	name     string
	keys     []string
}

func (c *Client) init() {
	c.initOnce.Do(func() {
		c.name = "sum"
		c.keys = append(c.keys, "k1")
		c.merge("k1:a")
	})
}

func (c *Client) merge(msg string) bool {
	if !c.check(msg) {
		return false
	}
	fmt.Println(c.name, "merged", msg)
	return true
}

func (c *Client) check(msg string) bool {
	for _, k := range c.keys {
		if strings.HasPrefix(msg, k) {
			return true
		}
	}
	return false
}

func (c *Client) Lookup(msg string) bool {
	c.init()
	return c.merge(msg)
}

func main() {
	c := &Client{}
	fmt.Println(c.Lookup("k1:b"), c.Lookup("k2:c"))
}
