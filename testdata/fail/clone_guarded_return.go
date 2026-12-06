// Returning a mutex-guarded slice field without //gbc:clone
// (docs/design/0063-translator-corpus-gaps-2.md decision 4): Go shares
// the slice, GBC cannot move it out from behind the lock guard; the hint
// names the directive, which run/clone_guarded_return.go uses.
package main

import (
	"fmt"
	"sync"
)

type Registry struct {
	mu    sync.Mutex
	names []string
}

func (r *Registry) Add(n string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names = append(r.names, n)
}

func (r *Registry) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.names // ERROR move "cannot move out of r.names, which is behind a lock guard (//gbc:take on the statement leaves a zero value, //gbc:clone copies it); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 26"
}

func main() {
	r := &Registry{}
	r.Add("a")
	fmt.Println(r.Names())
}
