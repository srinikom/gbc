// A value of a defined function type owns its closure
// (docs/design/0063-translator-corpus-gaps-2.md decision 7), so a
// literal of that type cannot capture a pointer into another value's
// storage: the closure may outlive the borrow.
package main

import "fmt"

type Getter func() string

type store struct{ names []string }

func (s *store) getter(i int) Getter {
	p := &s.names[i]
	return func() string { return *p } // CANNOT "owning closure cannot capture p"
}

func main() {
	s := &store{names: []string{"a", "b"}}
	g := s.getter(1)
	fmt.Println(g())
}
