// gocompat

// Borrowed results in func specs (M58 T4,
// docs/design/0048-func-type-directives.md decisions 1-2): a lookup
// callback returns a pointer into its argument (func(ref)ref), a
// mutable one (func(mut)mut) the caller writes through, a slice of it
// (func(ref)view), or a pointer into data it captures; named functions
// used only as such callbacks take the spec (qty, qtyToRaise); the literal's
// result becomes the borrowed type and its returns are lent. The run
// covers an early return and a recovered panic in a callback.
package main

import (
	"fmt"
	"strings"
)

type Item struct {
	Name string
	Qty  int
	Tags []string
}

//gbc:param key=func(ref)ref
func total(items []Item, key func(it *Item) *int) int {
	s := 0
	for i := range items {
		s += *key(&items[i])
	}
	return s
}

//gbc:param pick=func(mut)mut
func addAll(items []Item, n int, pick func(it *Item) *int) {
	for i := range items {
		p := pick(&items[i])
		*p += n
	}
}

//gbc:param tags=func(ref)view
func joinTags(items []Item, tags func(it *Item) []string) string {
	var parts []string
	for i := range items {
		for _, t := range tags(&items[i]) {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, ",")
}

// longest returns the index of the item whose name (as key sees it) is
// longest, stopping at an empty one.
//
//gbc:param key=func(ref)ref
func longest(items []Item, key func(it *Item) *string) int {
	best := -1
	for i := range items {
		k := key(&items[i])
		if *k == "" {
			return best
		}
		if best < 0 || len(*k) > len(*key(&items[best])) {
			best = i
		}
	}
	return best
}

func qty(it *Item) *int { return &it.Qty }

func qtyToRaise(it *Item) *int { return &it.Qty }

func safeTotal(items []Item) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	n = total(items, func(it *Item) *int {
		if it.Qty < 0 {
			panic("negative " + it.Name)
		}
		return &it.Qty
	})
	return n, nil
}

func main() {
	items := []Item{{"bolt", 3, []string{"m6"}}, {"washer", 5, nil}, {"nut", 1, []string{"m6", "zinc"}}}
	addAll(items, 10, func(it *Item) *int { return &it.Qty })
	fmt.Println(total(items, func(it *Item) *int { return &it.Qty }))
	addAll(items, 1, qtyToRaise)
	fmt.Println(total(items, qty))
	fmt.Println(joinTags(items, func(it *Item) []string { return it.Tags }))

	fallback := 100
	fmt.Println(total(items, func(it *Item) *int {
		if len(it.Tags) == 0 {
			return &fallback
		}
		return &it.Qty
	}))

	fmt.Println(longest(items, func(it *Item) *string { return &it.Name }))
	items[1].Name = ""
	fmt.Println(longest(items, func(it *Item) *string { return &it.Name }))

	fmt.Println(safeTotal(items))
	items[2].Qty = -1
	fmt.Println(safeTotal(items))
}
