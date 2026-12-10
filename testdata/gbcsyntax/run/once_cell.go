//go:build gbc

package main

// once[T] and sync.Once (docs/design/0072-translator-corpus-gaps-4.md
// decision 1): Do(f) runs f at most once, f gets the value as a
// mut[T]; Get() is a ref[T] after Do returned, from any goroutine. A
// panicking f leaves the cell done with what it wrote; Do called again
// from its own function and Get before Do panic (Go deadlocks, or
// races). Peek() (decision 1c) is the value once Do finished and T's
// zero value before, never the cell's value while Do may write it
// (also not a once(v) literal's value), from any goroutine; Peek from
// Do's own function panics (Go reads the partial value there). The
// leak check covers the value's destruction.

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

type Lazy struct {
	src string
	val once[LazyVal]
}

type LazyVal struct {
	up    string
	parts []string
	runs  int
}

func (l ref[Lazy]) build(g mut[LazyVal]) {
	g.up = strings.ToUpper(&l.src)
	g.parts = strings.Split(&l.src, &",")
	g.runs++
}

func (l ref[Lazy]) Up() ref[string] {
	l.val.Do(func(g mut[LazyVal]) { l.build(g) })
	return &l.val.Get().up
}

func fill(o ref[once[LazyVal]], fail bool) {
	defer func() { fmt.Println("recovered:", recover()) }()
	o.Do(func(g mut[LazyVal]) {
		g.parts = append(g.parts, "first")
		if fail {
			panic("fill failed")
		}
		g.parts = append(g.parts, "second")
	})
}

func again(o ref[once[LazyVal]]) {
	defer func() { fmt.Println("recovered:", recover()) }()
	o.Do(func(g mut[LazyVal]) { o.Do(func(h mut[LazyVal]) {}) })
}

func early(o ref[once[LazyVal]]) {
	defer func() { fmt.Println("recovered:", recover()) }()
	fmt.Println(o.Get().runs)
}

func peekOwn(o ref[once[LazyVal]]) {
	defer func() { fmt.Println("recovered:", recover()) }()
	o.Do(func(g mut[LazyVal]) {
		g.runs = 1
		fmt.Println(o.Peek().runs)
	})
}

func peeks() {
	var z once[LazyVal]
	fmt.Println(z.Peek().runs, z.Peek().up == "", len(z.Peek().parts))
	lit := once(LazyVal{up: "lit", runs: 9})
	fmt.Println(lit.Peek().runs, lit.Peek().up == "")
	lit.Do(func(g mut[LazyVal]) { g.runs++ })
	fmt.Println(lit.Peek().runs, lit.Peek().up)
	var own once[LazyVal]
	peekOwn(&own)
	fmt.Println(own.Peek().runs)

	// readers racing with Do see the zero value or the whole value
	c := arc(once(LazyVal{}))
	var torn atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			if i == 3 {
				c.Do(func(g mut[LazyVal]) {
					g.up = "UP"
					g.parts = append(g.parts, "a", "b")
					g.runs = 2
				})
				return
			}
			v := c.Peek()
			if v.runs != 0 && (v.up != "UP" || len(v.parts) != 2) {
				torn.Add(1)
			}
		})
	}
	wg.Wait()
	fmt.Println(c.Peek().runs, c.Peek().parts, torn.Load())
}

func main() {
	peeks()
	var o sync.Once
	n := 0
	for i := 0; i < 3; i++ {
		o.Do(func() { n++ })
	}
	fmt.Println(n)

	l := arc(Lazy{src: "a,b,c"})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() { fmt.Println(*l.Up()) })
	}
	wg.Wait()
	fmt.Println(l.val.Get().runs, len(l.val.Get().parts))

	var p once[LazyVal]
	fill(&p, true)
	fill(&p, false)
	fmt.Println(p.Get().parts)

	var q once[LazyVal]
	again(&q)
	fmt.Println(q.Get().runs)

	r := once(LazyVal{up: "set"})
	early(&r)
	r.Do(func(g mut[LazyVal]) { g.runs = 5 })
	fmt.Println(r.Get().up, r.Get().runs)
}
