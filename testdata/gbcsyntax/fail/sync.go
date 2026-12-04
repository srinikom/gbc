//go:build gbc

package main

// Ownership errors for mutexes and guards (docs/design/0011-sync.md): a
// guard borrows its mutex, data borrowed through a guard borrows the
// guard, read guards are read-only, and Unlock consumes the guard.

import (
	"fmt"
	"sync"
)

type Account struct {
	name    string
	balance int
}

func (a mut[Account]) Deposit(n int) { a.balance += n }

func escapeGuard() ref[int] {
	m := mutex(1)
	g := m.Lock()
	return &*g // ERROR lifetime "cannot return a reference to local variable g" // ERROR lifetime "cannot return a reference to local variable m"
}

func moveWhileLocked() {
	m := mutex(Account{})
	g := m.Lock()
	m2 := m // ERROR borrow "cannot move out of m because it is borrowed"
	g.balance++
	fmt.Println(m2.Lock().balance)
}

func destroyWhileLocked() {
	var g2 ref[int]
	{
		m := mutex(Account{})
		g := m.Lock()   // ERROR lifetime "m does not live long enough"
		g2 = &g.balance // ERROR lifetime "g does not live long enough"
	}
	fmt.Println(*g2)
}

func refOutlivesUnlock() {
	m := mutex(Account{})
	g := m.Lock()
	b := &g.balance
	g.Unlock() // ERROR borrow "cannot move out of g because it is borrowed"
	fmt.Println(*b)
}

func useAfterUnlock() {
	m := mutex(Account{})
	g := m.Lock()
	g.Unlock()
	g.balance++ // ERROR move "use of moved value: g"
}

func readGuards() {
	rw := rwmutex(Account{})
	r := rw.RLock()
	r.balance = 1    // ERROR mutability "cannot assign to r.balance, which is behind a read-lock guard (RLock)"
	p := mut(r.name) // ERROR mutability "cannot borrow r.name as mutable, as it is behind a read-lock guard (RLock)"
	fmt.Println(p)
}

func moveOut() {
	m := mutex(Account{"a", 1})
	g := m.Lock()
	acct := *g     // ERROR move "cannot move out of *g, which is behind a lock guard"
	name := g.name // ERROR move "cannot move out of g.name, which is behind a lock guard"
	fmt.Println(acct.balance, name)
	keep := clone(g.name)
	taken := take(g.name)
	fmt.Println(keep, taken)
}

func writeGuard() {
	m := mutex(Account{})
	g := m.Lock()
	g.Deposit(5)
	g.balance++
	*g = Account{"b", 2}
	p := mut(g.balance)
	*p = 3
}

// scoped goroutines may lock a borrowed mutex, but not use the data
// directly
func scoped() {
	m := mutex(0)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() { *m.Lock() += i })
	}
	m = mutex(5) // ERROR borrow "cannot assign to m because it is borrowed"
	wg.Wait()
}

func main() {}
