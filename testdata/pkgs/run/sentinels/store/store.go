package store

import "errors"

// Sentinel errors: callers compare against them by identity.
var (
	ErrNotFound = errors.New("store: not found")
	ErrClosed   = errors.New("store: closed")
)

type Store struct {
	keys   []string
	closed bool
}

func (s ref[Store]) Get(k ref[string]) (int, error) {
	if s.closed {
		return 0, ErrClosed
	}
	for i := range s.keys {
		if s.keys[i] == *k {
			return i, nil
		}
	}
	return 0, ErrNotFound
}

func New(keys []string) Store { return Store{keys: keys} }

func (s mut[Store]) Close() { s.closed = true }
