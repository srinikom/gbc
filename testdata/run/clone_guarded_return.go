// gocompat
// //gbc:clone on a return of a mutex-guarded field
// (docs/design/0063-translator-corpus-gaps-2.md decision 4): the field
// is copied under the held lock (GBC names it through the lock guard),
// so the caller's copy is independent of later writes, as the
// directive says (Go would share the slice). A guarded string passed on
// is copied exactly without a directive (it failed the same way).
package main

import (
	"errors"
	"fmt"
	"sync"
)

type Registry struct {
	mu    sync.Mutex
	names []string
	msg   string
}

func (r *Registry) Add(n string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names = append(r.names, n)
	r.msg = "last: " + n
}

func (r *Registry) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	//gbc:clone
	return r.names
}

func (r *Registry) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.New(r.msg) // a string: an exact copy, no directive needed
}

func main() {
	r := &Registry{}
	r.Add("a")
	r.Add("b")
	ns := r.Names()
	err := r.Err()
	r.Add("c")
	fmt.Println(ns, len(ns), err)
	fmt.Println(r.Names(), r.Err())
}
