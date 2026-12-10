package main

// A parameter of a defined function type that a goroutine calls keeps
// the owning type (docs/design/0072-translator-corpus-gaps-4.md decision
// 7o).

import (
	"fmt"
	"sync"
)

type Job func(n int)

func spawn(wg *sync.WaitGroup, j Job) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		j(1)
	}()
}

type T struct{ name string }

func (t *T) run() {
	var wg sync.WaitGroup
	spawn(&wg, func(n int) { fmt.Println(t.name, n) }) // ERROR lifetime "owning closure cannot capture t"
	wg.Wait()
}

func main() {
	t := &T{name: "x"}
	t.run()
}
