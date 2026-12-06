//go:build gbc

package main

// sync.CountingWaitGroup moves like any owned value (it is not Copy) and
// cannot be moved while borrowed, so a Wait in progress keeps it in
// place (docs/design/0060-shared-waitgroup.md, ownership invariants).

import "sync"

type Group struct {
	wg sync.CountingWaitGroup
	n  int
}

func moved() {
	var wg sync.CountingWaitGroup
	w2 := wg
	wg.Add(1) // ERROR move "use of moved value: wg"
	w2.Add(1)
	w2.Done()
}

func movedWhileBorrowed() {
	var wg sync.CountingWaitGroup
	r := &wg
	w2 := wg // ERROR borrow "cannot move out of wg because it is borrowed"
	r.Wait()
	w2.Wait()
}

func throughArc() {
	g := arc(Group{n: 1})
	g.wg.Add(1)
	w := g.wg // ERROR move "cannot move out of g.wg, which is shared by an arc handle"
	g.n = 2   // ERROR mutability "cannot assign to g.n, which is shared by an arc handle"
	w.Wait()
}

func main() {
	moved()
	movedWhileBorrowed()
	throughArc()
}
