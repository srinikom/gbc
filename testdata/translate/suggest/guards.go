package main

// Directive suggestions (M48 T4): a mutex whose lock region writes
// nothing visibly suggests //gbc:guards with the fields it protects
// (which the translator cannot name, so TestSuggestionsResolve does not
// apply it).

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu   sync.Mutex // CANNOT "add //gbc:guards FIELD... above line 14, naming the fields it protects"
	hits map[string]int
}

func (s *Stats) bump(k string) { s.hits[k]++ }

func (s *Stats) Hit(k string) {
	s.mu.Lock()
	s.bump(k)
	s.mu.Unlock()
}

func main() {
	s := &Stats{hits: map[string]int{}}
	s.Hit("a")
	fmt.Println(s.hits["a"])
}
