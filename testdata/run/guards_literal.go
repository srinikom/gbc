// gocompat
package main

// Guarded fields (//gbc:guards) read inside a composite literal of their
// own type go through the held guard, and //gbc:take on a field nested in
// a guarded field moves it out (docs/design/0066-translator-corpus-gaps-3.md
// decision 8).

import (
	"errors"
	"fmt"
	"sync"
)

type state struct {
	n    int
	rerr error
}

type digest struct {
	mu sync.Mutex //gbc:guards s
	s  uint32
}

func (d *digest) Clone() *digest {
	d.mu.Lock()
	defer d.mu.Unlock()
	return &digest{s: d.s}
}

func (d *digest) Sum() uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s
}

func (d *digest) Add(x uint32) {
	d.mu.Lock()
	d.s += x
	d.mu.Unlock()
}

type R struct {
	mu sync.Mutex //gbc:guards s
	s  state
}

func (r *R) Fail(msg string) {
	r.mu.Lock()
	r.s.rerr = errors.New(msg)
	r.mu.Unlock()
}

func (r *R) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	//gbc:take
	return r.s.rerr
}

func main() {
	d := &digest{}
	d.Add(3)
	c := d.Clone()
	d.Add(1)
	fmt.Println(c.Sum(), d.Sum())
	r := &R{}
	r.Fail("x")
	fmt.Println(r.Err())
}
