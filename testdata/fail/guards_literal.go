// A field nested in a guarded field is moved out only with //gbc:take
// (docs/design/0066-translator-corpus-gaps-3.md decision 8).
package main

import (
	"errors"
	"fmt"
	"sync"
)

type state struct {
	n    int
	rerr error
}

type R struct {
	mu sync.Mutex //gbc:guards s
	s  state
}

func (r *R) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.s.rerr // ERROR move "cannot move out of r.s.rerr, which is behind a lock guard (//gbc:take on the statement leaves a zero value)"
}

func main() {
	r := &R{}
	r.mu.Lock()
	r.s.rerr = errors.New("x")
	r.mu.Unlock()
	fmt.Println(r.Err())
}
