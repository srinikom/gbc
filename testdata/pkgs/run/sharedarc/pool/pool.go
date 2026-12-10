// Package pool declares a pool-shaped type shared through arc handles
// (//gbc:shared arc, docs/design/0076-database-sql.md decision 8).
package pool

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var closes atomic.Int64

// Closes reports how many pools have been closed.
func Closes() int64 { return closes.Load() }

// Pool hands out numbered slots to many goroutines. name is set by New
// and only read afterwards; the slots are behind mu; the counters are
// atomics.
//
//gbc:shared arc
type Pool struct {
	name string
	mu   sync.Mutex //gbc:guards st
	st   state
	hits atomic.Int64
}

type state struct {
	next  int
	taken []int
}

// New returns an empty pool.
func New(name string) *Pool {
	return &Pool{name: name}
}

// Take hands out the next slot.
func (p *Pool) Take() int {
	p.mu.Lock()
	p.st.next++
	n := p.st.next
	p.st.taken = append(p.st.taken, n)
	p.mu.Unlock()
	p.hits.Add(1)
	return n
}

// Name returns the pool's name.
func (p *Pool) Name() string { return p.name }

// Hits returns how many slots were taken.
func (p *Pool) Hits() int64 { return p.hits.Load() }

// Sum returns the sum of the slots taken.
func (p *Pool) Sum() int {
	p.mu.Lock()
	s := 0
	for _, n := range p.st.taken {
		s += n
	}
	p.mu.Unlock()
	return s
}

// Close reports the pool's totals; the last handle dropped closes a
// pool the program did not close.
//
//gbc:closer
func (p *Pool) Close() error {
	closes.Add(1)
	fmt.Println("close", p.name, p.Hits(), p.Sum())
	return nil
}
