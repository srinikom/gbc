// gocompat
package main

// Captured variables of other Copy types shared with //gbc:shared (M56,
// docs/design/0046-shared-captures.md decision 3): each becomes an
// arc[mutex[T]]; a statement that changes it locks it, reads take a
// copy under the lock. Owning closures, goroutines, wg.Go, loops and a
// closure panicking while it holds the lock.

import (
	"fmt"
	"sync"
)

type point struct{ x, y int }

func (p point) sum() int { return p.x + p.y }

func (p *point) bump() { p.x++ }

func floats() (func(float64), func() float64) {
	//gbc:shared
	total := 0.0
	calls := 0 // an integer: an atomic, no directive needed
	add := func(x float64) { total += x; calls++ }
	get := func() float64 { return total + float64(calls)/100 }
	return add, get
}

func points() {
	//gbc:shared
	var p point
	fs := []func(){func() { p.x += 2 }, func() { p.bump() }}
	for i := range fs {
		fs[i]()
	}
	if p.x > 2 {
		p.y = p.sum() * 10
	}
	for p.x < 6 {
		p.x++
	}
	fmt.Println("points", p, p.sum())
}

func goroutines() {
	//gbc:shared
	grid := [3]int8{}
	done := make(chan bool)
	for i := 0; i < 3; i++ {
		go func() {
			grid[i] += int8(i + 1)
			done <- true
		}()
	}
	for range 3 {
		<-done
	}
	var wg sync.WaitGroup
	wg.Go(func() { grid[0] = 9 })
	wg.Wait()
	sum := 0
	for _, g := range grid {
		sum += int(g)
	}
	fmt.Println("goroutines", grid, sum)
}

func panics() (r float64) {
	//gbc:shared
	level := float64(1.5)
	fs := []func(int){func(n int) {
		level *= factor(n) // panics while the statement holds the lock
	}}
	defer func() {
		if recover() != nil {
			r = level // the unwinding released the lock
		}
	}()
	fs[0](1)
	fs[0](3)
	return 0
}

func factor(n int) float64 {
	if n > 2 {
		panic("too high")
	}
	return float64(n) * 2
}

func main() {
	add, get := floats()
	add(1.5)
	add(2.25)
	fmt.Println("floats", get())
	points()
	goroutines()
	fmt.Println("panics", panics())
}
