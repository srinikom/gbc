// Locks held as Go holds them (docs/design/0047-deferred-references-and-
// held-guards.md decisions 6 and 7). A deferred Unlock in a nested block
// keeps the mutex until the function returns in Go (in a loop, Go
// deadlocks on the second Lock), while GBC's guard ends with the block:
// an error. A call in a lock region of an inferred mutex that reaches an
// access the translator would lock again (Go takes no lock there) would
// deadlock: an error at the call, for a method on the same receiver
// (also through another method) and for a package-level mutex through
// any call. Explicit re-locking, other receivers and function literals'
// top-level blocks are not errors.
package main

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu    sync.Mutex
	total int
}

func (s *Stats) totalLocked() int { return s.total }

func (s *Stats) viaOther() int { return s.totalLocked() + 1 }

func (s *Stats) Add(n int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += n
	return s.totalLocked() // CANNOT "s.mu is locked here and s.totalLocked would lock it again where it uses s.total"
}

func (s *Stats) AddTwice(n int) int {
	s.mu.Lock()
	s.total += n
	v := s.viaOther() // CANNOT "s.mu is locked here and s.viaOther would lock it again where it uses s.total"
	s.mu.Unlock()
	return v
}

// another value of the type: not the lock this region holds
func (s *Stats) Merge(o *Stats) {
	s.mu.Lock()
	s.total += o.totalLocked()
	s.mu.Unlock()
}

func (s *Stats) nested(c bool) {
	if c {
		s.mu.Lock()
		defer s.mu.Unlock() // CANNOT "defer s.mu.Unlock() in a nested block holds s.mu until the function returns in Go, but GBC's lock ends with the block"
		s.total++
	}
	fmt.Println("after")
}

func (s *Stats) loop() {
	for i := 0; i < 2; i++ {
		s.mu.Lock()
		defer s.mu.Unlock() // CANNOT "defer s.mu.Unlock() in a nested block"
		s.total++
	}
}

func (s *Stats) literal() {
	func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total++
	}()
}

var logMu sync.Mutex
var lines []string

func count() int { return len(lines) }

// exported: never a helper (callers in other packages cannot pass the
// guard), so the call in the region is the error
func Count() int { return len(lines) }

func logCount() {
	logMu.Lock()
	lines = append(lines, "count")
	n := Count() // CANNOT "logMu is locked here and this call may lock it again"
	logMu.Unlock()
	fmt.Println(n)
}

func logf(msg string) {
	logMu.Lock()
	lines = append(lines, msg)
	n := count() // a helper of logMu (0074 decision 2): its call below, without logMu held, is the error
	logMu.Unlock()
	fmt.Println(n)
}

func main() {
	s := &Stats{}
	fmt.Println(s.Add(1), s.AddTwice(1))
	s.Merge(&Stats{})
	s.nested(true)
	s.loop()
	s.literal()
	logf("x")
	logCount()
	fmt.Println(count()) // CANNOT "count reads lines, which logMu guards, and is called here without logMu held: lock logMu around the call"
}
