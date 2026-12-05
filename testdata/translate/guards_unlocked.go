// A //gbc:guards mutex that no code locks (yet): the fields it names
// still move into its mutex[...] (docs/design/0040-go-source-mode.md
// "//gbc:guards"), struct literals set them, and the program compiles
// while nothing else touches them. It was "sync.Mutex is not supported"
// (M53 T8 finding). An RWMutex lowers to rwmutex[...].
package main

import (
	"fmt"
	"sync"
)

type Cache struct {
	name string

	mu    sync.Mutex //gbc:guards hits
	hits  int
	rw    sync.RWMutex //gbc:guards items
	items []string
}

func (c *Cache) Name() string { return c.name }

func main() {
	c := &Cache{name: "cache", hits: 1, items: []string{"a"}}
	fmt.Println(c.Name())
	var z Cache
	z.name = "zero"
	fmt.Println(z.Name())
}
