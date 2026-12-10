//go:build gbc

package main

// Type errors for mutexes, atomics and Send/Sync (docs/design/0011-sync.md).

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Counter struct{ n int }

func (c mut[Counter]) Inc() { c.n++ }

type Old struct {
	mu   sync.Mutex     // ERROR unsupported "sync.Mutex is not supported: use mutex[T], which owns the data it protects"
	rw   sync.RWMutex   // ERROR unsupported "sync.RWMutex is not supported: use rwmutex[T]"
	cond sync.Cond      // ERROR unsupported "sync.Cond is not supported"
	p    atomic.Pointer // ERROR unsupported "atomic.Pointer is not supported"
}

func methods() {
	m := mutex(Counter{})
	m.Unlock()  // ERROR type "m.Unlock undefined (type mutex[Counter] has methods Lock"
	m.TryLock() // ERROR type "m.TryLock undefined"
	g := m.Lock()
	g.RUnlock()       // ERROR type "g.RUnlock undefined (type guard[Counter]: use g.Unlock())"
	g.Unlock(1)       // ERROR type "too many arguments in call to g.Unlock"
	m.Lock().Unlock() // ERROR type "needs a guard variable"
	rw := rwmutex(1)
	rw2 := rwmutex(Counter{})
	r := rw2.RLock()
	r.Inc()    // ERROR mutability "cannot call method Counter.Inc with mut receiver through a shared reference r"
	r.Unlock() // ERROR type "r.Unlock undefined (type rguard[Counter]: use r.RUnlock())"
	var n atomic.Int64
	n.Add("x") // ERROR type "cannot use \"x\""
	n.Inc()    // ERROR type "n.Inc undefined (type atomic.Int64 has methods Load, Store"
	var b atomic.Bool
	b.Add(1)                // ERROR type "b.Add undefined"
	atomic.AddInt64(nil, 1) // ERROR unsupported "atomic.AddInt64 is not supported: use the typed atomics"
	x := 1
	_ = mutex(&x)  // ERROR unsupported "cannot be stored in a mutex"
	fmt.Println(m) // ERROR type "cannot format m (type mutex[Counter])"
}

func notCopy() {
	var a atomic.Int64
	b := clone(a) // ERROR type "cannot clone value of type atomic.Int64"
	m := mutex(1)
	m2 := clone(m) // ERROR type "cannot clone value of type mutex[int]"
	_, _ = b, m2
}

func sendSync() {
	c := cell(1)
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(*c.Borrow()) }) // ERROR send "wg.Go: the goroutine cannot use c (type cell[int]): it contains a cell[int], which checks its borrows without synchronization"
	wg.Wait()
	ac := arc(cell(1))
	go func() { fmt.Println(*ac.Borrow()) }() // ERROR send "owning closure cannot capture ac (type arc[cell[int]]): an owning closure may run on another goroutine, and it contains a cell[int]"
	am := arc(mutex(cell(1)))
	go func() { fmt.Println(*am.Lock().Borrow()) }()
	var ch chan arc[cell[int]] // ERROR send "channel element type arc[cell[int]] cannot be sent between goroutines"
	_ = ch
}

func main() {}
