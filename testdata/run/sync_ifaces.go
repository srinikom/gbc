// gocompat

// Thread-safe borrowed interfaces in Go input (M58,
// docs/design/0048-func-type-directives.md decision 5): an interface
// parameter that wg.Go goroutines read is lent as ref[I, sync] (inferred
// in sumAll, marked //gbc:param s=sync in maxOf); callers lend concrete
// values whose state is thread-safe (an atomic, a mutex-guarded field,
// plain data) or an owned interface variable. 0051 rejected these
// goroutines before (a borrowed interface is not Send or Sync).
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Source interface {
	Value(i int) int
}

type Fixed struct{ base int }

func (f *Fixed) Value(i int) int { return f.base + i }

type Hits struct{ n atomic.Int64 }

func (h *Hits) Value(i int) int {
	h.n.Add(1)
	return i * i
}

type Table struct {
	mu   sync.Mutex //gbc:guards rows
	rows []int
}

func (t *Table) Value(i int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.rows[i%len(t.rows)]
}

func sumAll(src Source, n int) int64 {
	var wg sync.WaitGroup
	var total atomic.Int64
	for i := 0; i < n; i++ {
		wg.Go(func() { total.Add(int64(src.Value(i))) })
	}
	wg.Wait()
	return total.Load()
}

//gbc:param s=sync
func maxOf(s Source, n int) int {
	best := s.Value(0)
	for i := 1; i < n; i++ {
		if v := s.Value(i); v > best {
			best = v
		}
	}
	return best
}

func main() {
	f := &Fixed{base: 10}
	fmt.Println(sumAll(f, 4), maxOf(f, 4))

	h := &Hits{}
	fmt.Println(sumAll(h, 5), h.n.Load())

	t := &Table{rows: []int{3, 1, 4, 1, 5}}
	fmt.Println(sumAll(t, 5), maxOf(t, 5))

	var owned Source = &Fixed{base: 1}
	fmt.Println(sumAll(owned, 3))
}
