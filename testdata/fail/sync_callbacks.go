package main

// Thread-safe callbacks in Go input (M58,
// docs/design/0048-func-type-directives.md decision 4): parallel's work
// is inferred func(sync, ...) because a wg.Go goroutine captures it, so
// every argument is checked: a literal writing a captured variable, one
// capturing a //gbc:shared value (an rc, not atomic), and a plain
// function parameter passed on are rejected. Accepted uses:
// testdata/run/sync_callbacks.go.

import (
	"fmt"
	"sync"
)

func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

//gbc:shared
type Cache struct {
	m map[int]int
}

func racy() {
	n := 0
	parallel(4, func(i int) { n += i }) // ERROR send "it changes n, which the goroutines calling it would share (use a mutex or an atomic)"
	fmt.Println(n)
}

func sharedCache(c *Cache) {
	parallel(4, func(i int) { fmt.Println(c.m[i]) }) // ERROR send "it captures c (type rc[cell[Cache]]): rc handles are not thread-safe"
}

func forward(f func(int)) {
	parallel(2, f) // ERROR send "cannot use f (type func(int)) as a thread-safe func (func(sync, int)): its captures are not known here, so it may not be safe to call from several goroutines (only a local bound once to a function literal or a named function can be converted); add //gbc:param f=sync above line 39"
}

func main() {}
