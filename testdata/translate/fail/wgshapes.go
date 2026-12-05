// WaitGroup shapes that stay rejected (0043 decision 7).
package main

import (
	"fmt"
	"sync"
)

// Add(n) before a loop that may start fewer goroutines
func withBreak(xs []int) {
	var wg sync.WaitGroup
	wg.Add(len(xs)) // CANNOT "wg.Add(len(xs)) is translated only just before the go statements it counts"
	for _, x := range xs {
		if x < 0 {
			break
		}
		go func(v int) {
			defer wg.Done()
			fmt.Println(v)
		}(x)
	}
	wg.Wait()
}

func conditional(xs []int) {
	var wg sync.WaitGroup
	wg.Add(len(xs)) // CANNOT "is translated only just before the go statements it counts"
	for _, x := range xs {
		if x > 0 {
			go func(v int) {
				defer wg.Done()
				fmt.Println(v)
			}(x)
		}
	}
	wg.Wait()
}

// Done not the last statement and not deferred
func doneEarly() {
	var wg sync.WaitGroup
	wg.Add(1) // CANNOT "wg.Add: GBC WaitGroups only run goroutines with wg.Go"
	go func() {
		wg.Done() // CANNOT "wg.Done: GBC WaitGroups only run goroutines with wg.Go"
		fmt.Println("after")
	}()
	wg.Wait()
}

// a WaitGroup in a struct (shared with goroutines)
type group struct {
	wg sync.WaitGroup
	n  int
}

func (g *group) run(f func()) {
	g.wg.Add(1) // CANNOT "g.wg.Add: GBC WaitGroups only run goroutines with wg.Go"
	go func() {
		defer g.wg.Done() // CANNOT "g.wg.Done: GBC WaitGroups only run goroutines with wg.Go"
		f()
	}()
}

func main() {
	withBreak([]int{1, -1})
	conditional([]int{1, -1})
	doneEarly()
	var g group
	g.run(func() {})
	g.wg.Wait()
}
