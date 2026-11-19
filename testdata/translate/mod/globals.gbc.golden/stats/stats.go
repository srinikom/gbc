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

var counts = mutex(map[string]int{})

func Hit(name ref[string]) {
	calls.Add(1)
	_g := counts.Lock()
	(*_g)[clone(*name)]++
	_g.Unlock()
}

func Count(name ref[string]) int {
	_g2 := counts.Lock()
	return (*_g2)[(*name)]
}

func Calls() int64 { return calls.Load() }

func Names() []string {
	_g3 := counts.Lock()
	var out []string
	for k := range *_g3 {
		out = append(out, clone(*k))
	}
	_g3.Unlock()
	sort.Strings(mut(out[:]))
	return out
}
