// gocompat
package main

// Regression: after g.Release() / g.Unlock() moved a guard out, its
// scope-end Drop (a no-op) still counted as a use of the guard, so the
// guarded variable stayed borrowed until the end of the scope ("cannot
// assign to c because it is borrowed"). Found by M37 (Go by Example
// generics translated with -rc: tail = tail.next after a BorrowMut).
// GBC releases the cell guard of each statement on a //gbc:shared value
// with Release, and a //gbc:guards mutex with Unlock, before the
// variable is reassigned.

import (
	"fmt"
	"sync"
)

//gbc:shared
type box struct{ v int }

type counter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

//gbc:shared
type node struct {
	next *node
	val  int
}

func main() {
	c := &box{v: 1}
	c.v = 2
	c = &box{v: 3} // reassigning the cell after the release
	fmt.Println(c.v)

	m := counter{n: 10}
	m.mu.Lock()
	m.n += 1
	m.mu.Unlock()
	m = counter{n: 20}
	m.mu.Lock()
	fmt.Println(m.n)
	m.mu.Unlock()

	tail := &node{val: 1}
	head := tail
	for i := 2; i <= 4; i++ {
		tail.next = &node{val: i}
		tail = tail.next // the list step of the translated generics example
	}
	for p := head; p != nil; p = p.next {
		fmt.Println(p.val)
	}
}
