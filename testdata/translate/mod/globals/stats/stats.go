// Package stats keeps package-level mutable state used from main:
// an atomic counter and a map guarded by a mutex (0016 patterns, across
// packages).
package stats

import (
	"sort"
	"sync"
	"sync/atomic"
)

var calls atomic.Int64

var mu sync.Mutex
var counts = map[string]int{}

func Hit(name string) {
	calls.Add(1)
	mu.Lock()
	counts[name]++
	mu.Unlock()
}

func Count(name string) int {
	mu.Lock()
	defer mu.Unlock()
	return counts[name]
}

func Calls() int64 { return calls.Load() }

func Names() []string {
	mu.Lock()
	var out []string
	for k := range counts {
		out = append(out, k)
	}
	mu.Unlock()
	sort.Strings(out)
	return out
}
