package main

// expvar (M81 T5, docs/design/0080-html-template-expvar-suffixarray.md
// decision 4): the registry calls String through shared references from
// other goroutines (/debug/vars), so a type whose String changes its
// receiver is not an expvar.Var; Var is cloneable (Get, Map.Get and Do
// hand out another Var), so a type holding a mutex is not one either
// (expvar's own Int, Float, String and Map are the shared variables).

import (
	"expvar"
	"strconv"
	"sync"
)

type counter struct{ n int }

func (c *counter) String() string { c.n++; return strconv.Itoa(c.n) }

type locked struct {
	mu sync.Mutex
	n  int
}

func (l *locked) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strconv.Itoa(l.n)
}

func main() {
	expvar.Publish("c", &counter{}) // ERROR type "counter does not implement expvar.Var (method String has receiver mut[counter] but expvar.Var declares it shared"
	expvar.Publish("l", &locked{})  // ERROR type "locked does not implement expvar.Var (locked is not cloneable: it holds a mutex"
	m := expvar.NewMap("m")
	m.Set("c", &counter{}) // ERROR type "counter does not implement expvar.Var (method String has receiver mut[counter] but expvar.Var declares it shared"
}
