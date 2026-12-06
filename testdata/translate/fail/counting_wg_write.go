// The fields of a struct shared through arc[T] (it holds a WaitGroup,
// docs/design/0060-shared-waitgroup.md decision 5) are read-only through
// the handle: a field goroutines change needs a mutex or an atomic.
package main

import (
	"fmt"
	"sync"
)

type counter struct {
	wg sync.WaitGroup
	n  int
}

func (c *counter) add() {
	defer c.wg.Done()
	c.n++
}

func main() {
	c := &counter{}
	for i := 0; i < 3; i++ {
		c.wg.Add(1)
		go c.add() // CANNOT "cannot call method counter.add with mut receiver through a shared reference"
	}
	c.wg.Wait()
	fmt.Println(c.n)
}
