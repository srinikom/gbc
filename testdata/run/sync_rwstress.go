package main

// Readers and writers on one rwmutex[T] and one mutex[T] (M25, wait
// queues on per-mutex locks): some critical sections panic, and the
// guard's destruction during unwinding releases the lock. A lost wakeup
// would leave a goroutine parked forever (deadlock or hang). Run 100
// times on 1, 2 and 8 workers when the wait queues change
// (progress/M25-scheduler-scaling.md).

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var torn atomic.Int64
var recovered atomic.Int64

func write(m ref[rwmutex[[2]int]], fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	g := m.Lock()
	g[0]++
	g[1]++
	if fail {
		panic("writer fails holding the lock")
	}
}

func read(m ref[rwmutex[[2]int]], fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	r := m.RLock()
	if r[0] != r[1] {
		torn.Add(1)
	}
	if fail {
		panic("reader fails holding the lock")
	}
}

func bump(m ref[mutex[int]], fail bool) {
	defer func() {
		if recover() != nil {
			recovered.Add(1)
		}
	}()
	g := m.Lock()
	*g += 1
	if fail {
		panic("locker fails holding the lock")
	}
}

func main() {
	pair := rwmutex([2]int{})
	count := mutex(0)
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
	g := pair.Lock()
	fmt.Println("writes", g[0], g[1], "torn reads", torn.Load())
	fmt.Println("count", *count.Lock(), "recovered", recovered.Load())
}
