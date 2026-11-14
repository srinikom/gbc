package main

// Sorting owned elements with destructors (docs/design/0014-stdlib.md):
// a comparator that panics mid-sort leaves every element in the slice
// exactly once (checked by key and by destructor counts), the panic is
// recovered, and the slice can be sorted again.

import (
	"fmt"
	"slices"
	"sort"
	"sync/atomic"
)

var drops atomic.Int64

type Item struct {
	key  int
	name *string
}

func (it mut[Item]) Drop() { drops.Add(1) }

func mk(n int) []Item {
	var xs []Item
	for i := 0; i < n; i++ {
		b := new(string)
		*b = fmt.Sprint("item", (i*7919)%n)
		xs = append(xs, Item{key: (i * 7919) % n, name: b})
	}
	return xs
}

func sortPanics(xs mut[[]Item], after int) {
	calls := 0
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	slices.SortFunc(xs, func(a, b ref[Item]) int {
		calls++
		if calls == after {
			panic("comparator failed")
		}
		return a.key - b.key
	})
}

func main() {
	for _, n := range []int{5, 40, 200} {
		before := drops.Load()
		{
			xs := mk(n)
			sortPanics(mut(xs), n)
			seen := make([]bool, n)
			for i := range xs {
				seen[xs[i].key] = true
			}
			all := true
			for _, s := range seen {
				all = all && s
			}
			fmt.Println(n, len(xs), all, drops.Load()-before)
			sort.Slice(mut(xs), func(a, b ref[Item]) bool { return a.key < b.key })
			fmt.Println(xs[0].key, xs[n-1].key, *xs[n/2].name, slices.IsSortedFunc(&xs, func(a, b ref[Item]) int { return a.key - b.key }))
		}
		fmt.Println("dropped", drops.Load()-before)
	}
}
