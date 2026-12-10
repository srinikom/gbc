package main

// sync.Map (docs/design/0072-translator-corpus-gaps-4.md decision 5 (B)):
// a loaded value is a borrow of a hidden handle; reassigned by
// LoadOrStore (x/mod/sumdb's parCache shape), in an if statement's init, a Range callback's borrowed
// parameters.

import (
	"fmt"
	"sync"
)

type entry struct {
	mu sync.Mutex
	n  int
}

type cache struct{ m sync.Map }

func (c *cache) hit(key string) int {
	e, ok := c.m.Load(key)
	if !ok {
		e, _ = c.m.LoadOrStore(key, &entry{})
	}
	x := e.(*entry)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.n++
	return x.n
}

func main() {
	var c cache
	c.hit("a")
	fmt.Println(c.hit("a"))
	if v, ok := c.m.Load("a"); ok {
		fmt.Println(v.(*entry).n)
	}
	c.m.Range(func(k, v any) bool {
		fmt.Println(k)
		return true
	})
}
