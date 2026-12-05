// gocompat
package main

// Map-entry borrows in Go (M59, docs/design/0045-generic-and-map-borrows.md
// decisions 6-8): //gbc:result borrows(x) results that are entries of a
// map holding pointers or slices, reached through a map parameter or a
// field of the source, a box element of a slice field, and a box field
// and a slice field of the source. The caller writes
// through a mutable entry result in place; the map is not changed while
// a result is used. Entries own strings and slices, so the leak check
// covers the normal return, the early return and the recovered panic.

import (
	"fmt"
	"strings"
)

type Counter struct {
	Name string
	N    int
}

type Registry struct {
	byName  map[string]*Counter
	tags    map[string][]string
	current *Counter
	order   []string
	recent  []*Counter
}

// Get returns the counter stored under name, in place.
//
//gbc:result borrows(r)
func (r *Registry) Get(name string) *Counter { return r.byName[name] }

// Tags returns the tags of name, a view of the map's slice.
//
//gbc:result borrows(r)
func (r *Registry) Tags(name string) []string { return r.tags[name] }

// Current returns the box the registry owns.
//
//gbc:result borrows(r)
func (r *Registry) Current() *Counter { return r.current }

// Order returns the slice the registry owns, as a view.
//
//gbc:result borrows(r)
func (r *Registry) Order() []string { return r.order }

// Recent returns a counter the registry's slice owns, in place.
//
//gbc:result borrows(r)
func (r *Registry) Recent(i int) *Counter { return r.recent[i] }

// lookup borrows an entry of a map parameter.
//
//gbc:result borrows(m)
func lookup(m map[string]*Counter, k string) *Counter { return m[k] }

// firstTags borrows the first two tags of an entry.
//
//gbc:result borrows(m)
func firstTags(m map[string][]string, k string) []string { return m[k][:2] }

// bump returns early when the counter reaches the limit.
func bump(r *Registry, name string, limit int) string {
	c := r.Get(name)
	for i := 0; i < 10; i++ {
		if c.N >= limit {
			return fmt.Sprint(c.Name, " stopped at ", c.N)
		}
		c.N++
	}
	return "done"
}

// tagAt panics on a short tag list; the caller recovers.
func tagAt(r *Registry, name string, i int) (tag string, err string) {
	defer func() {
		if p := recover(); p != nil {
			err = "no tag"
		}
	}()
	ts := r.Tags(name)
	return strings.ToUpper(ts[i]), ""
}

// countOf reads a counter that may be missing: Go returns nil from Get
// and panics at c.N; GBC panics in Get, at the return (a reference is
// never nil). Either way the panic is recovered here.
func countOf(r *Registry, name string) (n int, err string) {
	defer func() {
		if p := recover(); p != nil {
			err = "missing " + name
		}
	}()
	c := r.Get(name)
	return c.N, ""
}

func main() {
	r := Registry{
		byName:  map[string]*Counter{"a": {"a", 1}, "b": {"b", 5}},
		tags:    map[string][]string{"a": {"x", "y", "z"}, "b": {"w"}},
		current: &Counter{"cur", 0},
		order:   []string{"a", "b"},
		recent:  []*Counter{{"r", 1}},
	}
	c := r.Get("a")
	c.N += 10 // writes the entry in place
	fmt.Println(r.byName["a"].N)
	fmt.Println(r.Get("b").N)

	cur := r.Current()
	cur.N = 3
	fmt.Println(r.current.N, r.Order())
	rc := r.Recent(0)
	rc.N++
	fmt.Println(r.recent[0].N)

	fmt.Println(r.Tags("a"), len(r.Tags("missing")))
	fmt.Println(bump(&r, "b", 8), bump(&r, "b", 2), r.byName["b"].N)
	fmt.Println(tagAt(&r, "a", 2))
	fmt.Println(tagAt(&r, "b", 3))
	fmt.Println(countOf(&r, "a"))
	fmt.Println(countOf(&r, "zz"))

	m := map[string]*Counter{"k": {"k", 7}}
	l := lookup(m, "k")
	l.N *= 2
	fmt.Println(l.Name)
	fmt.Println(m["k"].N) // l is no longer used

	ts := map[string][]string{"t": {"p", "q", "r"}}
	ft := firstTags(ts, "t")
	ft[0] = "P"
	fmt.Println(ft)
	fmt.Println(ts["t"])
	ts["u"] = []string{"s"} // the borrow ended: the map may change
	fmt.Println(len(ts))
}
