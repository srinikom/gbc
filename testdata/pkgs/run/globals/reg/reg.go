// Package reg keeps shared mutable state in package-level variables with
// interior mutability: an atomic counter and a mutex-protected map.
package reg

import (
	"fmt"
	"sync/atomic"
)

type Res struct{ Name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.Name) }

var hits atomic.Int64
var table = mutex(map[string]int{})

// Names is read-only: borrows of it live for the whole program.
var Names = []string{"ab", "abcd", "abc"}

var First = Res{Name: "reg.First"}
var Last = Res{Name: "reg.Last"}

func Hit(name string) int64 {
	g := table.Lock()
	g[name]++
	return hits.Add(1)
}

func Get(name string) int {
	g := table.Lock()
	return g[name]
}

// Longest returns a borrow of an element of a package-level variable.
func Longest() ref[string] {
	best := &Names[0]
	for i := range Names {
		if len(Names[i]) > len(*best) {
			best = &Names[i]
		}
	}
	return best
}

// Label is a borrowing struct whose borrow may come from a global.
type Label[a lifetime] struct{ Text ref[string, a] }

func (l ref[Label[a]]) Len() int { return len(*l.Text) }
