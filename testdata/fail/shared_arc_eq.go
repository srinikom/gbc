// Handles of a //gbc:shared arc type do not compare with == (0076
// decision 8: rejected unless a later design allows identity, M80 T3).
package main

import (
	"fmt"
	"sync"
)

//gbc:shared arc
type Pool struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (p *Pool) Add() {
	p.mu.Lock()
	p.n++
	p.mu.Unlock()
}

func main() {
	a := &Pool{}
	b := a
	a.Add()
	fmt.Println(a == b) // ERROR type "operator == not defined on a (type arc[Pool]); GBC has no pointer identity comparison"
	fmt.Println(a != nil)
}
