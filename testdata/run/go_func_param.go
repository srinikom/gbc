// gocompat
package main

// A function parameter captured by a goroutine's literal is an owning
// closure the goroutine takes (errgroup's Group.Go), and //gbc:clone
// above a statement moving two elements clones both
// (docs/design/0066-translator-corpus-gaps-3.md decisions 7 and 8).

import (
	"fmt"
	"sync"
)

type Group struct {
	wg sync.WaitGroup
	mu sync.Mutex //gbc:guards n
	n  int
}

func (g *Group) Go(f func() int) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		v := f()
		g.mu.Lock()
		g.n += v
		g.mu.Unlock()
	}()
}

func run(f func() string, done chan string) {
	go func() {
		done <- f()
	}()
}

type V struct {
	name string
	tags []string
}

func main() {
	g := &Group{}
	for i := 1; i <= 3; i++ {
		k := i
		g.Go(func() int { return k * 10 })
	}
	g.wg.Wait()
	g.mu.Lock()
	fmt.Println(g.n)
	g.mu.Unlock()

	done := make(chan string)
	who := "world"
	run(func() string { return "hello " + who }, done)
	fmt.Println(<-done)

	vs := []V{{"a", []string{"x"}}, {"b", nil}}
	//gbc:clone
	pair := [2]V{vs[0], vs[1]}
	pair[0].name = "changed"
	pair[0].tags[0] = "y"
	fmt.Println(vs[0].name, pair[0].name, pair[1].name, len(vs))
}
