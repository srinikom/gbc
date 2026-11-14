package main

// A panic while holding a lock unwinds and destroys the guard, which
// unlocks (no poisoning, Go semantics); the data keeps what the panicking
// code wrote. Guards release on early returns too.

import (
	"fmt"
	"sync"
)

type State struct {
	step int
	log  []string
}

func risky(m ref[mutex[State]], fail bool) {
	g := m.Lock()
	g.step++
	g.log = append(g.log, fmt.Sprint("step", g.step))
	if fail {
		panic(fmt.Sprint("failed at step ", g.step))
	}
}

func early(m ref[mutex[State]], n int) int {
	g := m.Lock()
	if n > 0 {
		return g.step + n // unlocked after the result is computed
	}
	return g.step
}

func main() {
	m := mutex(State{})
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
				g := m.Lock()
				g.step++
				if w == 3 && i == 50 {
					panic("worker 3 gives up")
				}
			}
		})
	}
	wg.Wait()
	g := m.Lock()
	fmt.Println("final step:", g.step, "log:", g.log)
}
