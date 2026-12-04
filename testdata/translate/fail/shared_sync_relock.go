// Re-locking a //gbc:shared sync value within one statement (M48 T9,
// review 2026-12-03: a compile error; LockChecked is the run-time
// backstop). The check goes by type: a call made while a Counter is
// locked that may lock any Counter is rejected, through a closure
// argument, a method taking another handle, a function value, an
// interface method that fmt calls, and a function value passed to
// another package. A goroutine and a call that never locks a Counter
// are fine.
package main

import (
	"fmt"
	"sort"
)

//gbc:shared sync
type Counter struct{ n int }

func (c *Counter) Apply(f func(int) int) {
	c.n = f(c.n)
}

func (c *Counter) Merge(o *Counter) { c.n += o.n }

func (c *Counter) Add(k int) { c.n += k }

type Shown struct{ c *Counter }

func (s Shown) String() string { return fmt.Sprint(s.c.n) }

func double(x int) int { return 2 * x }

func main() {
	c := &Counter{}
	other := &Counter{n: 1}
	c.Apply(func(x int) int { // CANNOT "c is locked for this statement (Counter is //gbc:shared sync) and this code may lock a Counter again (deadlock)"
		return x + other.n
	})
	c.Merge(other) // CANNOT "c is locked for this statement"
	peek := func() int { return other.n }
	c.Add(peek())                  // CANNOT "c is locked for this statement"
	fmt.Println(c.n, Shown{other}) // CANNOT "c is locked for this statement"
	xs := []int{3, 1, 2}
	less := func(i, j int) bool { return xs[i]+other.n < xs[j] }
	sort.Slice(xs, less)
	c.Add(len(xs)) // separate statements: fine
	sort.Slice(xs, less)
	// function values go by signature: Apply calls its f, and a
	// func(int) int closure above locks a Counter, so this is rejected
	// although double does not lock
	c.Apply(double) // CANNOT "c is locked for this statement"
	n := other.n
	c.Add(n)
	go c.Add(other.n)
	fmt.Println(c.n, n, xs)
}
