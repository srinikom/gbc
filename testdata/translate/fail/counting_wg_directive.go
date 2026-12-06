// A struct holding a WaitGroup is shared through arc[T] without a lock
// (docs/design/0060-shared-waitgroup.md decision 5): //gbc:shared sync
// would lock it around Wait, blocking its goroutines' Done.
package main

import "sync"

//gbc:shared sync // CANNOT "pool has a sync.WaitGroup field, so it is shared through arc[pool] without a lock"
type pool struct {
	wg sync.WaitGroup
	n  int
}

func main() {
	p := &pool{n: 1}
	p.wg.Add(1)
	go func() { p.wg.Done() }()
	p.wg.Wait()
}
