package main

// docs/design/0072-translator-corpus-gaps-4.md decision 4: a
// //gbc:locked helper reading list elements through its caller's guard
// still has to be called with the mutex held (0047 decision 5).

import (
	"container/list"
	"fmt"
	"sync"
)

type waiter struct {
	n     int64
	ready chan<- struct{}
}

type Weighted struct {
	size    int64
	cur     int64
	mu      sync.Mutex
	waiters list.List
}

func (s *Weighted) Release(n int64) {
	s.mu.Lock()
	s.cur -= n
	s.notifyWaiters()
	s.mu.Unlock()
}

func (s *Weighted) Kick() {
	s.notifyWaiters() // ERROR translate "s.notifyWaiters is //gbc:locked mu: s.mu is not locked here"
}

//gbc:locked mu
func (s *Weighted) notifyWaiters() {
	for {
		next := s.waiters.Front()
		if next == nil {
			break
		}
		w := next.Value.(waiter)
		if s.size-s.cur < w.n {
			break
		}
		s.cur += w.n
		s.waiters.Remove(next)
		close(w.ready)
	}
}

func main() {
	s := &Weighted{size: 1}
	s.Release(0)
	s.Kick()
	fmt.Println(s.size)
}
