package main

import (
	"fmt"
	"sync"
)

// Early Unlock on a path that returns, RWMutex readers, a guarded map.
type Cache struct {
	mu    sync.RWMutex
	data  map[string]int
	hits  int
	limit int
}

func NewCache(limit int) *Cache { return &Cache{data: map[string]int{}, limit: limit} }

func (c *Cache) Get(k string) (int, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.data[k]
	return v, ok
}

func (c *Cache) Put(k string, v int) bool {
	c.mu.Lock()
	if len(c.data) >= c.limit {
		c.mu.Unlock()
		return false
	}
	c.data[k] = v
	c.hits++
	c.mu.Unlock()
	return true
}

func main() {
	c := NewCache(3)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c.Put(fmt.Sprint("k", i%4), i)
		}(i)
	}
	wg.Wait()
	n := 0
	for i := 0; i < 4; i++ {
		if _, ok := c.Get(fmt.Sprint("k", i)); ok {
			n++
		}
	}
	fmt.Println(n, c.limit)
}
