// Package store keeps two names for one slice: Go shares it, GBC cannot.
package store

type Store struct {
	items map[string][]int
	last  []int
}

func New() *Store { return &Store{items: map[string][]int{}} }

func (s *Store) Put(k string, v []int) {
	s.items[k] = v
	s.last = v // CANNOT "v is used after it was moved (at line 12)"
}

func (s *Store) Len() int { return len(s.items) + len(s.last) }
