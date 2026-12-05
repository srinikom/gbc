// gocompat
package main

// Readers and writers on one rwmutex[T] and one mutex[T] (M25, wait
// queues on per-mutex locks): some critical sections panic, and the
// guard's destruction during unwinding releases the lock. A lost wakeup
// would leave a goroutine parked forever (deadlock or hang). Run 100
// times on 1, 2 and 8 workers when the wait queues change
// (progress/M25-scheduler-scaling.md). The sync.RWMutex and sync.Mutex
// fields become rwmutex[...] and mutex[...] over the fields they guard;
// a deferred Unlock is the guard's destruction.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var torn atomic.Int64
var recovered atomic.Int64

type pairLock struct {
	mu sync.RWMutex //gbc:guards v
	v  [2]int
}

type countLock struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func write(m *pairLock, fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.v[0]++
	m.v[1]++
	if fail {
		panic("writer fails holding the lock")
	}
}

func read(m *pairLock, fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v[0] != m.v[1] {
		torn.Add(1)
	}
	if fail {
		panic("reader fails holding the lock")
	}
}

func bump(m *countLock, fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n += 1
	if fail {
		panic("locker fails holding the lock")
	}
}

func main() {
	var pair pairLock
	var count countLock
	var wg sync.WaitGroup
	for w := 0; w < 3; w++ {
		wg.Go(func() {
			for i := 0; i < 2000; i++ {
				write(&pair, i%97 == w)
				bump(&count, i%89 == w)
			}
		})
	}
	for r := 0; r < 6; r++ {
		wg.Go(func() {
			for i := 0; i < 4000; i++ {
				read(&pair, i%101 == r)
				if i%4 == 0 {
					bump(&count, false)
				}
			}
		})
	}
	wg.Wait()
	pair.mu.Lock()
	fmt.Println("writes", pair.v[0], pair.v[1], "torn reads", torn.Load())
	pair.mu.Unlock()
	count.mu.Lock()
	fmt.Println("count", count.n, "recovered", recovered.Load())
	count.mu.Unlock()
}
