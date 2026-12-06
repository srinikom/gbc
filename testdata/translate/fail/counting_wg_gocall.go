// go h.M(args) on an arc handle becomes a goroutine literal only when the
// arguments are constants, variables or field selections
// (docs/design/0060-shared-waitgroup.md decision 6): a call argument
// would run on the new goroutine instead of the caller, so GBC's error
// stands.
package main

import (
	"fmt"
	"sync"
)

type pool struct {
	wg sync.WaitGroup
}

func (p *pool) work(n int) {
	defer p.wg.Done()
	fmt.Println(n)
}

func next() int { return 1 }

func main() {
	p := &pool{}
	p.wg.Add(1)
	go p.work(next()) // CANNOT "go statement: method work borrows its receiver"
	p.wg.Wait()
}
