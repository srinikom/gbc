//go:build gbc

package main

// Thread-safe borrowed interfaces (docs/design/0048-func-type-directives.md
// decision 5): ref[I, sync] is lent only from a Sync value, an owned
// interface (&x) or another ref[J, sync]. A ref[I] or mut[I] whose
// dynamic value is unknown, a value holding a cell or an rc, and
// spellings other than ref[I, sync] are rejected. Accepted uses:
// testdata/gbcsyntax/run/sync_ifaces.go.

import (
	"sync"
	"sync/atomic"
)

type getter interface{ Get() int }

type num struct{ n int }

func (x ref[num]) Get() int { return x.n }

type counter struct{ c cell[int] }

func (x ref[counter]) Get() int { return *x.c.Borrow() }

type shared struct{ r rc[int] }

func (x ref[shared]) Get() int { return *x.r }

func fanOut(g ref[getter, sync]) int {
	var wg sync.WaitGroup
	var total atomic.Int64
	for range 2 {
		wg.Go(func() { total.Add(int64(g.Get())) })
	}
	wg.Wait()
	return int(total.Load())
}

func fromRef(g ref[getter]) int {
	return fanOut(g) // ERROR send "a borrowed interface may refer to a value that is not safe to share between goroutines"
}

func fromMut(g mut[getter]) int {
	return fanOut(g) // ERROR send "a borrowed interface may refer to a value that is not safe to share between goroutines"
}

func fromDeref(g ref[getter]) int {
	return fanOut(&*g) // ERROR type "cannot dereference interface reference g"
}

func fromCell() int {
	c := counter{}
	return fanOut(&c) // ERROR send "it contains a cell[int]"
}

func fromRc() int {
	s := shared{r: rc(1)}
	return fanOut(&s) // ERROR send "rc handles are not thread-safe"
}

func mutSync(g mut[getter, sync]) {} // ERROR type "mut[getter, sync]: only a shared borrow of an interface can be thread-safe"

func notIface(n ref[num, sync]) {} // ERROR type "ref[num, sync]: only a shared borrow of an interface can be thread-safe"

func named[sync lifetime](g ref[getter, sync]) {} // ERROR type "sync cannot name a lifetime"

func three(g ref[getter, a, sync]) {} // ERROR type "ref takes a type and an optional lifetime"

func main() {
	n := num{3}
	_ = fanOut(&n)
	var o getter = &num{4}
	_ = fanOut(&o) // an owned interface: accepted
}
