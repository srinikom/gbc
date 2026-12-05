// gocompat
// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// Mutexes are not reentrant: locking one the goroutine already holds
// blocks forever, and with nothing else running the program reports a
// deadlock, as in Go (docs/design/0011-sync.md).

import (
	"fmt"
	"sync"
)

type state struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func main() {
	s := &state{n: 1}
	s.mu.Lock()
	fmt.Println("locked", s.n)
	relock(s)
	s.mu.Unlock()
}

func relock(s *state) {
	s.mu.Lock()
	fmt.Println("unreachable", s.n)
	s.mu.Unlock()
}
