package main

import (
	"fmt"
	"sync/atomic"
)

// Deferred calls in loops with ownership (docs/design/0022-defer-loops.md):
// values moved into deferred calls are destroyed exactly once, after their
// call; owned closures; borrows of data that outlives the loop; panics
// while records are pending; thousands of records (list growth).

var live atomic.Int64 // values alive

type Res struct{ id int }

func newRes(id int) Res {
	live.Add(1)
	return Res{id}
}

//gbc:drop
func (r *Res) Drop() { live.Add(-1) }

func peek(r *Res, log *[]int) { *log = append(*log, -r.id) }

func many(n int) int {
	sum := 0
	for i := 0; i < n; i++ {
		defer func(r Res) { sum += r.id }(newRes(i))
	}
	fmt.Println("pending:", live.Load())
	return 0
}

// The deferred calls share one log through a deferred literal that runs
// last: each loop record moves a Res in.
func order() (log []int) {
	keep := newRes(100)
	var got []Res
	defer func() {
		for i := range got {
			peek(&got[i], &log)
		}
		peek(&keep, &log)
	}()
	for i := 1; i <= 3; i++ {
		defer func(r Res) { got = append(got, r) }(newRes(i))
	}
	return []int{0}
}

func panicMid(n int) (done int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r, "live:", live.Load())
		}
	}()
	for i := 0; i < n; i++ {
		defer func(r Res) { done++ }(newRes(i))
		if i == 3 {
			panic("stop at 3")
		}
	}
	return -1
}

// closure returns an owning closure: r moves into it.
func closure(r Res) func() {
	return func() { fmt.Println("owned closure", r.id) }
}

func owned() {
	for i := 0; i < 3; i++ {
		f := closure(newRes(i)) // owns the Res
		defer f()
	}
	fmt.Println("owned body, live:", live.Load())
}

func borrowOuter() {
	names := []string{"a", "b", "c"}
	total := 0
	for i := range names {
		defer fmt.Println("name", names[i], i)
		total += i
	}
	defer fmt.Println("total", total)
}

func main() {
	many(5000)
	fmt.Println("after many:", live.Load())
	fmt.Println(order(), live.Load())
	fmt.Println("panicMid:", panicMid(10), "live:", live.Load())
	owned()
	fmt.Println("after owned:", live.Load())
	borrowOuter()
}
