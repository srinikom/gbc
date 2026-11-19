// Package store: Keep takes ownership of the slice it stores, so main's
// later use of the slice is rejected in main; Dup aliases a slice inside
// the library and is rejected here (0031 decision 5: diagnostics in
// whichever package they occur).
package store

type Store struct{ items []string }

func (s *Store) Keep(xs []string) { s.items = xs }

func (s *Store) Len() int { return len(s.items) }

func Dup(a []int) ([]int, []int) {
	b := a
	b[0] = 9
	return a, b // CANNOT "a is used after it was moved"
}
