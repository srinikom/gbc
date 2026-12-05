package main

// Func specs (M58, docs/design/0048-func-type-directives.md decision 2):
// a callback lent a shared borrow (//gbc:param f=func(ref)) cannot write
// through it; the error names the directive to change.

type Item struct {
	Name string
	Qty  int
}

//gbc:param f=func(ref)
func each(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func writeShared(items []Item) {
	each(items, func(it *Item) { it.Qty++ }) // ERROR mutability "cannot assign to it.Qty, which is behind a shared reference; f lends its arguments to the callback shared (//gbc:param f=func(ref) at line 12); use mut there"
}

func main() {}
