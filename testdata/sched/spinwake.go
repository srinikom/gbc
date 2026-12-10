package main

// main starts a goroutine and busy-waits (no blocking operation) until
// it has run, n times: semaphore_locked's `for sem2.Waiting() == 0 {}`.
// The goroutine sits in main's worker's runnext; another worker must
// take it. A worker that stopped spinning rechecked only the run queues,
// not runnext, so a goroutine readied while the last spinner was giving
// up was never run and main spun forever (the 3h48m hang of the
// semaphore_locked fixture). Prints "done n".

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

type box struct {
	mu   sync.Mutex
	flag int
}

func (b *box) set(v int) {
	b.mu.Lock()
	b.flag = v
	b.mu.Unlock()
}

func (b *box) get() int {
	b.mu.Lock()
	v := b.flag
	b.mu.Unlock()
	return v
}

var b box

func main() {
	n, _ := strconv.Atoi(os.Args[1])
	for i := 0; i < n; i++ {
		b.set(0)
		go func() {
			b.set(1)
		}()
		for b.get() != 1 {
		}
	}
	fmt.Println("done", n)
}
