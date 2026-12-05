// gocompat
package main

// A panic while holding a lock unwinds and destroys the guard, which
// unlocks (no poisoning, Go semantics); the data keeps what the panicking
// code wrote. Guards release on early returns too. The guard is the
// Lock of a //gbc:guards mutex, released where Go's deferred Unlock runs.

import (
	"fmt"
	"sync"
)

type State struct {
	mu   sync.Mutex //gbc:guards step log
	step int
	log  []string
}

func risky(m *State, fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.step++
	m.log = append(m.log, fmt.Sprint("step", m.step))
	if fail {
		panic(fmt.Sprint("failed at step ", m.step))
	}
}

func early(m *State, n int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n > 0 {
		return m.step + n // unlocked after the result is computed
	}
	return m.step
}

func work(m *State, w, i int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.step++
	if w == 3 && i == 50 {
		panic("worker 3 gives up")
	}
}

func main() {
	var m State
	for i := 0; i < 4; i++ {
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Println("recovered:", r)
				}
			}()
			risky(&m, i == 2)
		}()
	}
	fmt.Println(early(&m, 10), early(&m, 0))

	// a panicking goroutine releases the lock before it ends; other
	// goroutines keep using the mutex
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			defer func() { recover() }()
			for i := 0; i < 100; i++ {
				work(&m, w, i)
			}
		})
	}
	wg.Wait()
	m.mu.Lock()
	fmt.Println("final step:", m.step, "log:", m.log)
	m.mu.Unlock()
}
