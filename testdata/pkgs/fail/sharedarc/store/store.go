// Package store declares a type shared through arc handles that
// passes the //gbc:shared arc check (M80 T3); the fixture's errors are
// the checker's, at the writes and comparisons.
package store

import "sync"

// Store counts under its mutex.
//
//gbc:shared arc
type Store struct {
	name string
	mu   sync.Mutex //gbc:guards n
	n    int
}

func New(name string) *Store { return &Store{name: name} }

func (s *Store) Add() {
	s.mu.Lock()
	s.n++
	s.mu.Unlock()
}

func (s *Store) Name() string { return s.name }

// Rename writes an unguarded field through a handle.
func Rename(s *Store, name string) {
	s.name = name // ERROR mutability "cannot assign to s.name, which is shared by an arc handle"
}
