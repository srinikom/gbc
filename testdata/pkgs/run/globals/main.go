package main

// Package-level variables (docs/design/0013-packages.md): read-only data
// borrowed for the whole program, shared mutable state through atomics and
// mutexes from several goroutines, and destruction at exit in reverse
// initialization order (main's variables first, then reg's).

import (
	"fmt"
	"sync"

	"example.com/globals/reg"
)

type Res2 struct{ n string }

func (r mut[Res2]) Drop() { fmt.Println("drop", r.n) }

var M = Res2{"main.M"}
var Table = map[string]int{"x": 1, "y": 2}
var Boxed = &Res2{"main.Boxed"}

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 1000; j++ {
				reg.Hit("k")
			}
		})
	}
	wg.Wait()
	fmt.Println("hits", reg.Get("k"), "longest", *reg.Longest())

	// borrows of globals outlive the temporaries that produced them
	r := &reg.Names[0]
	for i := 0; i < 3; i++ {
		r = &reg.Names[i]
	}
	l := reg.Label{Text: &reg.First.Name}
	fmt.Println(*r, *l.Text, l.Len(), Table["y"], Boxed.n)
	for k, v := range Table {
		fmt.Println(k, v)
	}
	// clone copies a global; the copy is owned and mutable
	c := clone(reg.Names)
	c[0] = "z"
	fmt.Println(c, reg.Names)

	done := make(chan bool)
	d := clone(done)
	go func() {
		fmt.Println("goroutine sees", len(reg.Names), M.n)
		d <- true
	}()
	<-done
	fmt.Println("main returns")
}
