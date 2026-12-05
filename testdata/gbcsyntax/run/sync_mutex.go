//go:build gbc

package main

// mutex[T] and rwmutex[T] (docs/design/0011-sync.md): the lock owns its
// data; guards unlock when destroyed (scope end, early return, Unlock);
// mutexes in slices and struct fields, through ref and arc; heavy
// contention; a write guard excludes readers.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Account struct {
	name    string
	balance int
}

type Bank struct {
	accounts []mutex[Account]
	ops      atomic.Int64
}

func newBank(n int) Bank {
	var b Bank
	for i := 0; i < n; i++ {
		b.accounts = append(b.accounts, mutex(Account{fmt.Sprint("acct", i), 100}))
	}
	return b
}

// transfer locks two accounts in index order (no lock-order deadlock);
// both guards unlock on every return path.
func (b ref[Bank]) transfer(from, to, amt int) bool {
	if from == to {
		return false
	}
	lo, hi := min(from, to), max(from, to)
	g1 := b.accounts[lo].Lock()
	g2 := b.accounts[hi].Lock()
	b.ops.Add(1)
	src, dst := mut(*g1), mut(*g2)
	if from == hi {
		src, dst = mut(*g2), mut(*g1)
	}
	if src.balance < amt {
		return false
	}
	src.balance -= amt
	dst.balance += amt
	return true
}

func (b ref[Bank]) total() int {
	t := 0
	for i := 0; i < len(b.accounts); i++ {
		t += b.accounts[i].Lock().balance // temporary guard: one statement
	}
	return t
}

type Log struct {
	lines []string
}

func (l mut[Log]) add(s string) { l.lines = append(l.lines, s) }

func main() {
	bank := newBank(5)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Go(func() {
			for i := 0; i < 2000; i++ {
				bank.transfer((i+w)%5, (i*7+w)%5, i%13)
			}
		})
	}
	wg.Wait()
	fmt.Println("total preserved:", bank.total(), "ops:", bank.ops.Load())

	// methods on the guarded value; explicit early Unlock
	log := mutex(Log{})
	var wg2 sync.WaitGroup
	for w := 0; w < 3; w++ {
		wg2.Go(func() {
			for i := 0; i < 100; i++ {
				g := log.Lock()
				g.add("x")
				g.Unlock()
			}
		})
	}
	wg2.Wait()
	fmt.Println("log lines:", len(log.Lock().lines))

	// readers share, a writer excludes them: readers never see a torn
	// pair (a == b always)
	pair := rwmutex([2]int{})
	var torn atomic.Int64
	var wg3 sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg3.Go(func() {
			for i := 0; i < 3000; i++ {
				if i%10 == 0 {
					g := pair.Lock()
					g[0]++
					g[1]++
				} else {
					r := pair.RLock()
					if r[0] != r[1] {
						torn.Add(1)
					}
					r.RUnlock()
				}
			}
		})
	}
	wg3.Wait()
	fmt.Println("writes:", pair.RLock()[0], "torn reads:", torn.Load())

	// arc[mutex[T]] across unscoped goroutines
	counter := arc(mutex(0))
	done := make(chan bool)
	for w := 0; w < 4; w++ {
		go func(c arc[mutex[int]], d chan<- bool) {
			for i := 0; i < 5000; i++ {
				g := c.Lock()
				*g += 1
			}
			d <- true
		}(clone(counter), clone(done))
	}
	for w := 0; w < 4; w++ {
		<-done
	}
	fmt.Println("arc counter:", *counter.Lock())

	// a mutex moves like any value when it is not locked
	m := mutex([]string{"a"})
	moved := m
	g := moved.Lock()
	*g = append(*g, "b")
	fmt.Println(*g)
}
