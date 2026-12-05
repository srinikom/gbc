//go:build gbc

package main

// Shared-callable closures (docs/design/0032-shared-closures.md decisions
// 1-2): a borrowing closure that only reads its captures may be called
// through shared borrows, captured by several closures and borrowed by
// several wg.Go goroutines, which may call it concurrently when its
// captures are Sync. Built with the leak check; Res values are dropped
// after the last borrow.

import (
	"fmt"
	"sync"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Counts struct{ m map[string]int }

func (c mut[Counts]) add(k ref[string], n int) { c.m[clone(*k)] += n }

func main() {
	k := 2
	label := Res{name: "label"}
	f := func(x int) int { return x * k }
	show := func(x int) string { return fmt.Sprintf("%s=%d", label.name, f(x)) }
	g := func() int { return f(1) }
	h := func() int { return f(2) + g() }
	fmt.Println(g(), h(), f(3), show(4))

	// three goroutines share f and show; each also locks a mutex through
	// a shared-callable closure that captures the mutex
	c := mutex(Counts{m: map[string]int{}})
	inc := func(name ref[string], n int) {
		for range n {
			g := c.Lock()
			g.add(name, f(1))
			g.Unlock()
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { inc(&"a", 1000) })
	wg.Go(func() { inc(&"b", 500) })
	wg.Go(func() {
		inc(&"a", 10)
		_ = show(1)
	})
	wg.Wait()
	cg := c.Lock()
	fmt.Println(cg.m["a"], cg.m["b"])
	cg.Unlock()

	// early return through a shared call keeps the borrows sound
	first := func(xs view[int]) int {
		for _, x := range xs {
			if f(x) > 5 {
				return x
			}
		}
		return -1
	}
	xs, ys := []int{1, 2, 3, 4}, []int{0}
	fmt.Println(first(xs[:]), first(ys[:]))
	tmp := Res{name: "tmp"}
	use := func() string { return tmp.name + show(0) }
	fmt.Println(use(), use())
	// reference results of shared calls borrow the closure shared
	at := func() ref[int] { return &k }
	r1, r2 := at(), at()
	fmt.Println(*r1 + *r2)
	fmt.Println("end")
}

/* The same program in Go (go run prints identical output):
 *
 * package main
 *
 * import (
 * 	"fmt"
 * 	"sync"
 * )
 *
 * type Res struct{ name string }
 *
 * type Counts struct {
 * 	mu sync.Mutex
 * 	m  map[string]int
 * }
 *
 * func main() {
 * 	k := 2
 * 	label := Res{name: "label"}
 * 	f := func(x int) int { return x * k }
 * 	show := func(x int) string { return fmt.Sprintf("%s=%d", label.name, f(x)) }
 * 	g := func() int { return f(1) }
 * 	h := func() int { return f(2) + g() }
 * 	fmt.Println(g(), h(), f(3), show(4))
 *
 * 	c := &Counts{m: map[string]int{}}
 * 	inc := func(name string, n int) {
 * 		for range n {
 * 			c.mu.Lock()
 * 			c.m[name] += f(1)
 * 			c.mu.Unlock()
 * 		}
 * 	}
 * 	var wg sync.WaitGroup
 * 	wg.Go(func() { inc("a", 1000) })
 * 	wg.Go(func() { inc("b", 500) })
 * 	wg.Go(func() {
 * 		inc("a", 10)
 * 		_ = show(1)
 * 	})
 * 	wg.Wait()
 * 	fmt.Println(c.m["a"], c.m["b"])
 *
 * 	first := func(xs []int) int {
 * 		for _, x := range xs {
 * 			if f(x) > 5 {
 * 				return x
 * 			}
 * 		}
 * 		return -1
 * 	}
 * 	xs, ys := []int{1, 2, 3, 4}, []int{0}
 * 	fmt.Println(first(xs[:]), first(ys[:]))
 * 	tmp := Res{name: "tmp"}
 * 	use := func() string { return tmp.name + show(0) }
 * 	fmt.Println(use(), use())
 * 	at := func() *int { return &k }
 * 	r1, r2 := at(), at()
 * 	fmt.Println(*r1 + *r2)
 * 	fmt.Println("end")
 * 	// GBC drops tmp, then label, at the end of main
 * 	fmt.Println("drop tmp")
 * 	fmt.Println("drop label")
 * }
 */
