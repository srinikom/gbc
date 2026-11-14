package main

import (
	"fmt"
	"sort"
	"sync"
)

type P struct {
	name string
	age  int
}

type Cache struct {
	mu   sync.Mutex
	data map[string]int
}

func (c *Cache) lock()   { c.mu.Lock() } // CANNOT "without a matching Unlock in the same block"
func (c *Cache) unlock() { c.mu.Unlock() } // CANNOT "Unlock without a Lock earlier in the same block"

func (c *Cache) Get(k string) int {
	c.lock()
	defer c.unlock()
	return c.data[k]
}

func main() {
	ps := []P{{"b", 2}, {"a", 1}}
	order := []int{1, 0}
	sort.Slice(ps, func(i, j int) bool { return order[i] < order[j] }) // CANNOT "uses its index other than as ps[i]"
	c := &Cache{data: map[string]int{}}
	fmt.Println(ps, c.Get("x"))
}
