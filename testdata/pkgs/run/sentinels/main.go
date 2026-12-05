// gocompat
package main

// Sentinel errors across packages (docs/design/0014-stdlib.md): returning
// a sentinel copies it with the same identity; == and errors.Is compare
// identities, never messages.

import (
	"errors"
	"fmt"
	"io"

	"example.com/sentinels/store"
)

var ErrLocal = errors.New("store: not found") // same text, different identity

var ErrGone = store.ErrMissing // a re-export of a re-export, across packages

type opError struct {
	op  string
	err error
}

func (e *opError) Error() string { return e.op + ": " + e.err.Error() }

func (e *opError) Is(target error) bool { return e.err == target }

func lookup(s *store.Store, k string) error {
	_, err := s.Get(k)
	if err != nil {
		return &opError{op: "lookup " + k, err: err}
	}
	return nil
}

func main() {
	s := store.New([]string{"a", "b"})
	i, err := s.Get("b")
	fmt.Println(i, err == nil)
	_, err = s.Get("z")
	fmt.Println(err, err == store.ErrNotFound, err == ErrLocal, errors.Is(err, store.ErrNotFound))
	e := lookup(&s, "q")
	fmt.Println(e, errors.Is(e, store.ErrNotFound), errors.Is(e, store.ErrClosed), errors.Is(e, ErrLocal))
	s.Close()
	e = lookup(&s, "a")
	fmt.Println(e, errors.Is(e, store.ErrClosed))
	fmt.Println(ErrGone == store.ErrNotFound, errors.Is(err, ErrGone), store.ErrEOF == io.EOF, ErrGone == ErrLocal)
	errs := []error{store.ErrNotFound, store.ErrClosed, ErrLocal, nil}
	for j := range errs {
		fmt.Println(j, errs[j] == store.ErrClosed, errors.Is(errs[j], ErrLocal))
	}
}
