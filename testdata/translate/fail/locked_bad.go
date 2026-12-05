// //gbc:locked misuse (docs/design/0047-deferred-references-and-held-
// guards.md decision 5): a helper runs only where its receiver's mutex
// is held by the caller, so it cannot be called outside a region, on
// another value, as a method value, in go or defer statements, through a
// receiver the function reassigns, as a writer under RLock, and it cannot
// lock its own mutex again. The directive needs a mutex field that some
// code locks.
package main

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu    sync.Mutex //gbc:guards total
	total int
	other sync.Mutex
}

//gbc:locked mu
func (s *Stats) addLocked(n int) { s.total += n }

//gbc:locked mu
func (s *Stats) totalLocked() int { return s.total }

//gbc:locked mu
func (s *Stats) resetLocked() {
	s.mu.Lock() // CANNOT "resetLocked runs with s.mu locked (//gbc:locked mu): locking it again deadlocks"
	s.total = 0
	s.mu.Unlock()
}

//gbc:locked other // CANNOT "//gbc:locked other: other is never locked, so no caller can hold it"
func (s *Stats) otherLocked() {}

//gbc:locked nope // CANNOT "//gbc:locked nope: Stats has no sync.Mutex or sync.RWMutex field nope"
func (s *Stats) nopeLocked() {}

func (s *Stats) Unlocked() int {
	return s.totalLocked() // CANNOT "s.totalLocked is //gbc:locked mu: s.mu is not locked here"
}

func (s *Stats) Merge(o *Stats) {
	s.mu.Lock()
	s.addLocked(o.totalLocked()) // CANNOT "o.totalLocked is //gbc:locked mu: o.mu is not locked here"
	s.mu.Unlock()
}

func (s *Stats) Value() func() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.totalLocked // CANNOT "s.totalLocked is //gbc:locked mu: call it directly with s.mu locked (not as a method value)"
}

func (s *Stats) Later() {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.addLocked(1) // CANNOT "s.addLocked is //gbc:locked mu: a go or defer statement runs it when s.mu may not be locked"
	go s.addLocked(2)    // CANNOT "s.addLocked is //gbc:locked mu: a go or defer statement"
}

func swap(s, t *Stats) {
	s.mu.Lock()
	s = t
	s.addLocked(1) // CANNOT "s.addLocked is //gbc:locked mu: its receiver must be a variable this function never reassigns"
	s.mu.Unlock()
}

type Table struct {
	rw   sync.RWMutex //gbc:guards rows
	rows []string
}

//gbc:locked rw
func (t *Table) addLocked(r string) { t.rows = append(t.rows, r) }

func (t *Table) Bad() {
	t.rw.RLock()
	t.addLocked("x") // CANNOT "t.addLocked writes data t.rw guards, but t.rw is only read-locked here (RLock)"
	t.rw.RUnlock()
}

func main() {
	s := &Stats{}
	fmt.Println(s.Unlocked(), s.Value()())
	s.Merge(&Stats{})
	s.Later()
	s.otherLocked()
	s.nopeLocked()
	swap(s, &Stats{})
	(&Table{}).Bad()
}
