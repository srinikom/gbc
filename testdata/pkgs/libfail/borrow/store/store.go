package store

type Store struct{ items []string }

func (s mut[Store]) Put(v string) { s.items = append(s.items, v) }

func (s mut[Store]) PutAll(xs []string) {
	for i := range xs {
		s.items = append(s.items, clone(xs[i]))
	}
}

// Drain moves the items out, then uses them after moving them again.
func (s mut[Store]) Drain() []string {
	out := take(s.items)
	moved := out
	_ = moved
	return out // ERROR move "use of moved value: out"
}
