package main

// Borrowed interfaces reaching a wg.Go goroutine through a func value
// (docs/design/0051-borrowed-interface-send.md): the borrow checker walks
// the closures a goroutine calls. Type-level paths: iface_borrow_send.go;
// method values bound through a borrowed interface (Go input makes such a
// parameter owned): testdata/gbcsyntax/fail/iface_borrow_send.go.

import (
	"fmt"
	"sync"
)

type getter interface{ Get() int }

// a local closure capturing it, called by the goroutine
func viaClosure(g getter) {
	f := func() int { return g.Get() }
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(f()) }) // ERROR send "wg.Go: the goroutine cannot call f, which captures g (type ref[getter]): it holds a borrowed interface"
	wg.Wait()
	fmt.Println(g.Get())
}

type num struct{ n int }

func (x num) Get() int { return x.n }

func main() {
	v := num{1}
	viaClosure(v)
}
