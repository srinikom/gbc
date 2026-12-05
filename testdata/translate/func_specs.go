package main

// Func specs (M58, docs/design/0048-func-type-directives.md decisions
// 1-2): f=func(mut) lowers f to func(it mut[Item]) and its calls to
// f(mut(items[i])); literal callers take the modes, as does bump (only
// used as such a callback); cmp=func(ref,ref) lends by-value items
// (cmp(&xs[i], &xs[best])); an interface method's spec binds its
// implementations.

import "fmt"

type Item struct {
	Name string
	Qty  int
}

//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func bump(it *Item) { it.Qty++ }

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

func main() {
	items := []Item{{"bolt", 3}, {"nut", 5}}
	n := 10
	forEach(items, func(it *Item) { it.Qty += n })
	forEach(items, bump)
	fmt.Println(items, maxBy(items, func(a, b Item) int { return a.Qty - b.Qty }))
	sh := &Shelf{items: items}
	restock(sh, 1)
	fmt.Println(sh.items)
}
