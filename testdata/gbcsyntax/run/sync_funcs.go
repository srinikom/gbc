//go:build gbc

package main

// Thread-safe function values (docs/design/0048-func-type-directives.md
// decision 3): a func(sync, ...) parameter is shared-callable and its
// captures are Sync, so wg.Go goroutines may all call it. Callers pass a
// function literal (checked at the call), a named function, a local
// bound once to a literal, a ref-receiver method value of a thread-safe
// receiver, or another thread-safe value. Res values are destroyed after
// the last goroutine (leak check), on the normal path and when a
// goroutine panics.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Totals struct{ sum int }

type Acc struct{ m mutex[Totals] }

func (a ref[Acc]) Add(n int) {
	g := a.m.Lock()
	g.sum += n
}

func (a ref[Acc]) Sum() int {
	g := a.m.Lock()
	return g.sum
}

// parallel calls work(0) .. work(n-1) from n goroutines.
func parallel(n int, work func(sync, i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

// twice passes its thread-safe parameter on, and forgets the marker.
func twice(work func(sync, i int)) {
	parallel(2, work)
	var plain func(i int) = work
	plain(100)
}

// lookup returns a borrow of its argument through a thread-safe callback.
func lookup(xs view[int], get func(sync, xs view[int], i int) ref[int]) int {
	var wg sync.WaitGroup
	var hits atomic.Int64
	for i := range len(xs) {
		wg.Go(func() { hits.Add(int64(*get(xs, i))) })
	}
	wg.Wait()
	return int(hits.Load())
}

var named atomic.Int64

func bumpNamed(i int) { named.Add(int64(i)) }

func main() {
	label := Res{name: "label"}
	var total atomic.Int64
	acc := Acc{m: mutex(Totals{})}

	parallel(4, func(i int) { total.Add(int64(i)) }) // a literal
	parallel(3, bumpNamed)                           // a named function
	add := func(i int) { acc.Add(i + len(label.name)) }
	parallel(3, add)     // a local bound once
	parallel(2, acc.Add) // a method value with a ref receiver
	twice(func(i int) { total.Add(int64(i)) })
	fmt.Println(total.Load(), named.Load(), acc.Sum())

	xs := []int{1, 2, 3, 4}
	fmt.Println(lookup(&xs, func(s view[int], i int) ref[int] { return &s[i] }))

	run("early", true, false)
	safeRun("panics")
	run("normal", false, false)
}

// run lends a Res to the goroutines, then returns early, panics or
// returns normally: the Res is destroyed once on each path.
func run(name string, early bool, fail bool) {
	r := Res{name: clone(name)}
	var n atomic.Int64
	parallel(3, func(i int) { n.Add(int64(len(r.name))) })
	if early {
		fmt.Println(name, n.Load(), "returns early")
		return
	}
	if fail {
		panic(clone(name) + " failed")
	}
	fmt.Println(name, n.Load())
}

func safeRun(name string) {
	defer func() { fmt.Println("recovered:", recover()) }()
	run(name, false, true)
}

/* The equivalent Go program (its go run output is sync_funcs.out; Go has
 * no destructors, so the drops are deferred prints):
 *
 * package main
 *
 * import (
 * 	"fmt"
 * 	"sync"
 * 	"sync/atomic"
 * )
 *
 * type Acc struct {
 * 	mu  sync.Mutex
 * 	sum int
 * }
 *
 * func (a *Acc) Add(n int) {
 * 	a.mu.Lock()
 * 	defer a.mu.Unlock()
 * 	a.sum += n
 * }
 *
 * func (a *Acc) Sum() int {
 * 	a.mu.Lock()
 * 	defer a.mu.Unlock()
 * 	return a.sum
 * }
 *
 * func parallel(n int, work func(i int)) {
 * 	var wg sync.WaitGroup
 * 	for i := range n {
 * 		wg.Go(func() { work(i) })
 * 	}
 * 	wg.Wait()
 * }
 *
 * func twice(work func(i int)) {
 * 	parallel(2, work)
 * 	plain := work
 * 	plain(100)
 * }
 *
 * func lookup(xs []int, get func(xs []int, i int) *int) int {
 * 	var wg sync.WaitGroup
 * 	var hits atomic.Int64
 * 	for i := range len(xs) {
 * 		wg.Go(func() { hits.Add(int64(*get(xs, i))) })
 * 	}
 * 	wg.Wait()
 * 	return int(hits.Load())
 * }
 *
 * var named atomic.Int64
 *
 * func bumpNamed(i int) { named.Add(int64(i)) }
 *
 * func main() {
 * 	label := "label"
 * 	defer fmt.Println("drop label")
 * 	var total atomic.Int64
 * 	acc := &Acc{}
 *
 * 	parallel(4, func(i int) { total.Add(int64(i)) })
 * 	parallel(3, bumpNamed)
 * 	add := func(i int) { acc.Add(i + len(label)) }
 * 	parallel(3, add)
 * 	parallel(2, acc.Add)
 * 	twice(func(i int) { total.Add(int64(i)) })
 * 	fmt.Println(total.Load(), named.Load(), acc.Sum())
 *
 * 	xs := []int{1, 2, 3, 4}
 * 	fmt.Println(lookup(xs, func(s []int, i int) *int { return &s[i] }))
 *
 * 	run("early", true, false)
 * 	safeRun("panics")
 * 	run("normal", false, false)
 * }
 *
 * func run(name string, early bool, fail bool) {
 * 	defer fmt.Println("drop", name)
 * 	var n atomic.Int64
 * 	parallel(3, func(i int) { n.Add(int64(len(name))) })
 * 	if early {
 * 		fmt.Println(name, n.Load(), "returns early")
 * 		return
 * 	}
 * 	if fail {
 * 		panic(name + " failed")
 * 	}
 * 	fmt.Println(name, n.Load())
 * }
 *
 * func safeRun(name string) {
 * 	defer func() { fmt.Println("recovered:", recover()) }()
 * 	run(name, false, true)
 * }
 */
