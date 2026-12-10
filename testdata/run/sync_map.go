// gocompat
package main

// sync.Map (docs/design/0072-translator-corpus-gaps-4.md decision 5 (B),
// M94 T7): values are held in shared handles; a loaded value is read
// through a shared borrow of its handle, and a value with a mutex is
// updated through it by several goroutines.

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

var cache sync.Map // repro N6: a package-level Map

type tile struct{ h, l int }

type counter struct {
	mu sync.Mutex
	n  int
}

func (c *counter) add(k int) {
	c.mu.Lock()
	c.n += k
	c.mu.Unlock()
}

func keys(m *sync.Map) string {
	var ks []string
	m.Range(func(k, v any) bool {
		ks = append(ks, fmt.Sprint(k, "=", v))
		return true
	})
	sort.Strings(ks)
	return strings.Join(ks, " ")
}

func main() {
	cache.Store("a", 1)
	v, ok := cache.Load("a")
	fmt.Println(v, ok)
	miss, ok := cache.Load("zz")
	fmt.Println(miss, ok, miss == nil)

	var m sync.Map
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				m.Store(fmt.Sprintf("k%d", i%10), i)
				m.LoadOrStore(i%7, fmt.Sprint("v", g))
				if i%5 == 0 {
					m.Delete(i % 7)
				}
				if x, ok := m.Load("k3"); ok {
					_ = x.(int)
				}
			}
		}(g)
	}
	wg.Wait()
	n := 0
	m.Range(func(k, v any) bool {
		if _, ok := k.(string); ok {
			n++
		}
		return true
	})
	fmt.Println("string keys", n)

	var s sync.Map
	s.Store("x", "ex")
	s.Store(1, "one")
	act, loaded := s.LoadOrStore("x", "other")
	fmt.Println(act, loaded)
	act2, loaded2 := s.LoadOrStore("y", "why")
	fmt.Println(act2, loaded2)
	old, had := s.Swap(1, "uno")
	fmt.Println(old, had)
	gone, was := s.LoadAndDelete("y")
	fmt.Println(gone, was)
	fmt.Println(s.CompareAndSwap(1, "uno", "eins"), s.CompareAndSwap(1, "uno", "x"))
	fmt.Println(s.CompareAndDelete("x", "nope"), s.CompareAndDelete("x", "ex"))
	fmt.Println(keys(&s))
	s.Clear()
	fmt.Println(keys(&s) == "")

	// a shared value with a mutex, updated through loaded handles
	var counters sync.Map
	counters.Store("hits", &counter{})
	var wg2 sync.WaitGroup
	for g := 0; g < 2; g++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			for i := 0; i < 1000; i++ {
				c, _ := counters.Load("hits")
				c.(*counter).add(1)
			}
		}()
	}
	wg2.Wait()
	c, _ := counters.Load("hits")
	counters.Delete("hits")
	fmt.Println(c.(*counter).n) // the value outlives its deletion

	// keys of struct and array types; an unhashable key panics as in Go
	var t sync.Map
	t.Store(tile{1, 2}, "a")
	t.Store([2]int{3, 4}, "b")
	ta, ok1 := t.Load(tile{1, 2})
	tb, ok2 := t.Load([2]int{3, 4})
	fmt.Println(ta, ok1, tb, ok2)
	defer func() { fmt.Println("recovered:", recover()) }()
	t.Store([]int{1}, "x")
}
