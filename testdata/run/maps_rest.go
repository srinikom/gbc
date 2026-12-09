// gocompat
package main

// The rest of package maps in Go programs (docs/design/0071-maps-rest.md):
// maps.Clone hands a copy of a locked map to the caller (Stats.Get, the
// blog's Part 1), DeleteFunc and EqualFunc callbacks over copyable and
// non-copyable values (the translator lends the latter, 0058), Insert
// from an iterator and Copy. A panic in a DeleteFunc callback is
// recovered. No value shares memory between two maps, so the output is
// Go's.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

type Stats struct {
	mu   sync.Mutex
	hits map[string]int
}

func (s *Stats) Hit(k string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits[k]++
}

func (s *Stats) Get() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.hits)
}

type Item struct {
	Name  string
	Price int
}

func main() {
	s := &Stats{hits: map[string]int{}}
	var wg sync.WaitGroup
	for _, k := range []string{"a", "b", "a", "c", "a"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Hit(k)
		}()
	}
	wg.Wait()
	snap := s.Get()
	snap["z"] = 100
	fmt.Println(snap, s.Get())

	var none map[string]int
	fmt.Println(maps.Clone(none) == nil)

	stock := map[string]int{"kiwi": 3, "plum": 0, "lime": 1, "fig": 0}
	maps.DeleteFunc(stock, func(k string, n int) bool { return n == 0 })
	fmt.Println(stock)

	words := map[string][]string{"a": {"apple", "avocado"}, "b": {"banana"}, "c": nil}
	maps.DeleteFunc(words, func(k string, ws []string) bool { return len(ws) == 0 })
	fmt.Println(len(words), slices.Sorted(maps.Keys(words)))

	items := map[string]Item{"x": {"pen", 2}, "y": {"ink", 5}}
	more := map[string]Item{"z": {"pad", 3}}
	maps.Copy(items, more)
	maps.DeleteFunc(items, func(k string, it Item) bool { return strings.HasPrefix(it.Name, "i") })
	fmt.Println(items)

	all := map[string]int{"q": 1}
	maps.Insert(all, maps.All(stock))
	fmt.Println(all)
	copied := map[string][]string{}
	maps.Insert(copied, maps.All(words))
	fmt.Println(copied, maps.EqualFunc(copied, words, func(a, b []string) bool { return slices.Equal(a, b) }))
	copied["b"] = append(copied["b"], "blueberry")
	fmt.Println(maps.EqualFunc(copied, words, func(a, b []string) bool { return slices.Equal(a, b) }))
	prices := map[string]float64{"pen": 2, "pad": 3}
	byName := map[string]int{}
	for _, it := range items {
		byName[it.Name] = it.Price
	}
	fmt.Println(maps.EqualFunc(byName, prices, func(n int, f float64) bool { return float64(n) == f }))

	func() {
		defer func() { fmt.Println("recovered:", recover(), len(stock)) }()
		maps.DeleteFunc(stock, func(k string, n int) bool {
			if n > 0 {
				panic("no deletes")
			}
			return false
		})
	}()
}
