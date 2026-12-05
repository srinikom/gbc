// gocompat

// Func specs (M58, docs/design/0048-func-type-directives.md decisions
// 1-2): //gbc:param f=func(mut) makes the parameters of a function-typed
// parameter borrowed, so a helper lends each element to its callback in
// place: function literals take the borrowed modes, a named function used
// only as such a callback takes them too, a by-value parameter lent
// shared (func(ref,ref)) compares without copying, and an interface
// method's spec binds every implementation. The callbacks return early
// (a visitor stopping the loop) and panic (recovered by the caller); the
// leak check covers each path.
package main

import (
	"errors"
	"fmt"
	"strings"
)

type Item struct {
	Name string
	Tags []string
	Qty  int
}

//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

// visit stops at the first item for which f reports false.
//
//gbc:param f=func(ref)
func visit(items []Item, f func(it *Item) bool) int {
	n := 0
	for i := range items {
		if !f(&items[i]) {
			return n
		}
		n++
	}
	return n
}

func bump(it *Item) { it.Qty++ }

func tag(it *Item) { it.Tags = append(it.Tags, "seen") }

//gbc:param cmp=func(ref,ref)
func maxBy(xs []Item, cmp func(a, b Item) int) int {
	best := 0
	for i := range xs {
		if cmp(xs[i], xs[best]) > 0 {
			best = i
		}
	}
	return best
}

// Store lends its items to a callback; every implementation takes the
// spec.
type Store interface {
	//gbc:param f=func(mut)
	Each(f func(it *Item))
}

type Shelf struct{ items []Item }

func (s *Shelf) Each(f func(it *Item)) {
	for i := range s.items {
		f(&s.items[i])
	}
}

func restock(s Store, n int) {
	s.Each(func(it *Item) { it.Qty += n })
}

var errEmpty = errors.New("empty name")

// check panics in the callback on an item without a name.
func check(items []Item) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errEmpty
		}
	}()
	forEach(items, func(it *Item) {
		if it.Name == "" {
			panic("no name")
		}
		it.Name = strings.ToUpper(it.Name)
	})
	return nil
}

func main() {
	items := []Item{{"bolt", nil, 3}, {"nut", nil, 5}, {"washer", nil, 1}}
	n := 10
	forEach(items, func(it *Item) { it.Qty += n })
	forEach(items, bump)
	forEach(items, tag)
	fmt.Println(items)

	total := 0
	seen := visit(items, func(it *Item) bool {
		total += it.Qty
		return it.Qty < 15
	})
	fmt.Println(seen, total)

	best := maxBy(items, func(a, b Item) int { return a.Qty - b.Qty })
	fmt.Println(items[best].Name, items[best].Qty)

	sh := &Shelf{items: []Item{{"gear", nil, 2}}}
	restock(sh, 5)
	sh.Each(func(it *Item) { it.Qty *= 3 })
	fmt.Println(sh.items[0].Name, sh.items[0].Qty)

	fmt.Println(check(items), items[0].Name)
	bad := []Item{{"ok", nil, 1}, {"", nil, 2}}
	fmt.Println(check(bad), bad[0].Name)
}
