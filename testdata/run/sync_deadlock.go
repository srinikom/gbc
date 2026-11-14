// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// Mutexes are not reentrant: locking one the goroutine already holds
// blocks forever, and with nothing else running the program reports a
// deadlock, as in Go (docs/design/0011-sync.md).

import "fmt"

func main() {
	m := mutex(1)
	g := m.Lock()
	fmt.Println("locked", *g)
	g2 := m.Lock()
	fmt.Println("unreachable", *g2)
}
