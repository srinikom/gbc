// //gbc:guards misuse (M48 T11): a field named by two mutexes, a mutex
// named as guarded data, and unlocked accesses to guarded fields (an
// error, not an implicit lock: review 2026-12-03), including a
// "Locked" helper that relies on its caller holding the mutex, and an
// access to a field of a //gbc:guards mutex that is never locked (it was
// "sync.Mutex is not supported").
package main

import (
	"fmt"
	"sync"
)

type Server struct {
	mu    sync.Mutex //gbc:guards hits
	hits  int
	logMu sync.Mutex //gbc:guards hits // CANNOT "//gbc:guards hits: hits is already guarded by mu"
	cfgMu sync.Mutex //gbc:guards logMu // CANNOT "//gbc:guards logMu: logMu is a mutex; a mutex guards data fields"
}

func (s *Server) Hit() {
	s.mu.Lock()
	s.hits++
	s.mu.Unlock()
}

func (s *Server) hitLocked() { s.hits++ } // CANNOT "s.hits is guarded by mu (//gbc:guards); lock s.mu first"

type Stats struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (st *Stats) N() int { return st.n } // CANNOT "st.n is guarded by mu (//gbc:guards); lock st.mu first"

func main() {
	fmt.Println((&Stats{n: 1}).N())
	s := &Server{}
	s.Hit()
	s.logMu.Lock()
	s.logMu.Unlock()
	s.hitLocked()
	fmt.Println(s.hits) // CANNOT "s.hits is guarded by mu (//gbc:guards); lock s.mu first"
}
