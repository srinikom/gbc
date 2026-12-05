// A //gbc:locked helper cannot return a pointer or sub-slice into the
// data its mutex guards (docs/design/0047-deferred-references-and-held-
// guards.md, unresolved questions): such a result would borrow the
// caller's guard, which Go input has no form for, so it stays an owning
// pointer and the borrow is the usual type error (never a reference that
// outlives the lock).
package main

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu   sync.Mutex //gbc:guards vals
	vals []int
}

//gbc:locked mu
func (s *Stats) firstLocked() *int { return &s.vals[0] } // CANNOT "cannot use &s.vals[0] (type ref[int]) as type *int in return statement"

func (s *Stats) First() int {
	s.mu.Lock()
	p := s.firstLocked()
	s.mu.Unlock()
	return *p
}

func main() {
	s := &Stats{vals: []int{1}}
	fmt.Println(s.First())
}
