// The checker's type advice names GBC syntax (&c.Inc, clone(...));
// Go input gets the Go-side fix instead: a //gbc:param pin, a
// //gbc:clone directive, or a //go:build gbc file (M53 T8 finding).
package main

import (
	"errors"
	"fmt"
)

type Counter struct{ n int }

func (c *Counter) Inc() { c.n++ }

type Hook struct{ f func() }

func mk(c *Counter) Hook {
	return Hook{f: c.Inc} // CANNOT "c.Inc would be an owning method value, which Go input cannot write: call c.Inc(...) where it is needed, or move this code to a //go:build gbc file"
}

func wrap(err error) error {
	return fmt.Errorf("wrap: %w", err) // CANNOT "%w needs an owned error (pin err owned with //gbc:param err=own on wrap)"
}

func main() {
	c := &Counter{}
	mk(c).f()
	fmt.Println(c.n, wrap(errors.New("e")))
	s := []int{1, 2, 3}
	v := s[1:]
	v = append(v, 1) // CANNOT "cannot append to a view: v borrows a fixed window of a slice; append to the owning slice, or copy it first (//gbc:clone on the statement that makes it)"
	fmt.Println(v)
}
