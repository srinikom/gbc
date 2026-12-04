package store

type Store struct{ items []string }

func (s *Store) Put(v string) { s.items = append(s.items, v) }

// PutAll takes the strings: the slice is the caller's no longer.
//
//gbc:param xs=own
func (s *Store) PutAll(xs []string) {
	for i := range xs {
		s.items = append(s.items, xs[i])
	}
}

// Drain moves the items out, then uses them after moving them again.
func (s *Store) Drain() []string {
	//gbc:take
	out := s.items
	//gbc:move
	moved := out
	_ = moved
	return out // ERROR move "use of moved value: out"
}
