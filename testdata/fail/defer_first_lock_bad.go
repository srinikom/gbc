package main

// docs/design/0074-globals-written-after-start.md decision 1: only a
// deferred Unlock immediately followed by the Lock of the same mutex is
// a lock region. A statement between them (Go would unlock an unlocked
// mutex if it panicked), a mismatched pair and a pair in a nested block
// keep their messages.

import (
	"fmt"
	"sync"
)

var (
	mu    sync.RWMutex
	count int
)

func compute() int { return 1 }

func between() {
	defer mu.Unlock() // ERROR translate "Unlock without a Lock earlier in the same block"
	x := compute()
	mu.Lock() // ERROR translate "mu.Lock() without a matching Unlock in the same block"
	count += x
}

func mismatched() int {
	defer mu.Unlock() // ERROR translate "Unlock without a Lock earlier in the same block"
	mu.RLock()        // ERROR translate "mu.RLock() without a matching RUnlock in the same block"
	return count
}

func nested(ok bool) {
	if ok {
		defer mu.Unlock() // ERROR translate "defer mu.Unlock() in a nested block holds mu until the function returns in Go, but GBC's lock ends with the block"
		mu.Lock()
		count++
	}
}

func main() {
	mu.Lock()
	count = 2
	mu.Unlock()
	between()
	fmt.Println(mismatched())
	nested(true)
}
