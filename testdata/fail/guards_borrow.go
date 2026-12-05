package main

// A pointer into data a mutex guards is a borrow of the lock
// (docs/design/0047-deferred-references-and-held-guards.md): it cannot
// be used after Unlock, and a deferred call keeps what it borrows until
// the function returns. The messages name the mutex and the field, not
// the translator's guard variable (decision 8).

import (
	"fmt"
	"sync"
)

type Acct struct {
	name    string
	mu      sync.Mutex //gbc:guards balance hist
	balance int
	hist    []int
}

func (a *Acct) afterUnlock() int {
	a.mu.Lock()
	p := &a.balance
	a.mu.Unlock() // ERROR borrow "cannot unlock a.mu while a reference into the data it guards is still used"
	return *p
}

func (a *Acct) deferredBorrow() {
	a.mu.Lock()
	defer a.mu.Unlock()
	defer fmt.Println(len(a.hist), a.hist)
	a.hist = append(a.hist, 1) // ERROR borrow "cannot assign to a.hist because it is borrowed"
}

var logMu sync.Mutex
var lines []string

func lastLine() string {
	logMu.Lock()
	lines = append(lines, "x")
	p := &lines[0]
	logMu.Unlock() // ERROR borrow "cannot unlock logMu while a reference into the data it guards is still used"
	return *p
}

func main() {
	a := &Acct{name: "a"}
	fmt.Println(a.afterUnlock())
	a.deferredBorrow()
	fmt.Println(lastLine())
}
