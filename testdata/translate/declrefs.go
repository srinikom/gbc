// References and views declared before they are assigned
// (docs/design/0047-deferred-references-and-held-guards.md decisions
// 1-4): var q *T and var s []T whose every assignment borrows become
// ref[T] / mut[T] (each &x a mut(x)) and view[T] / mutview[T] (each
// sub-slice a mut(...)); a borrowing call's result and a parameter
// count as borrows.
package main

import "fmt"

type Item struct {
	name  string
	count int
}

func find(items []Item, name string) *Item {
	for i := range items {
		if items[i].name == name {
			return &items[i]
		}
	}
	return &items[0]
}

func pickName(a, b *Item) string {
	var big *Item
	if a.count >= b.count {
		big = a
	} else {
		big = b
	}
	return big.name
}

func scale(s []int, all bool) {
	var w []int
	if all {
		w = s[:]
	} else {
		w = s[1:]
	}
	for i := range w {
		w[i] *= 2
	}
}

func main() {
	items := []Item{{"a", 1}, {"b", 2}}
	var it *Item
	it = find(items, "a")
	it.count += 10
	fmt.Println(items[0].count, pickName(&items[0], &items[1]))

	x, y := 1, 2
	var p *int
	if x > y {
		p = &x
	} else {
		p = &y
	}
	*p = 7
	fmt.Println(x, y)

	nums := []int{1, 2, 3}
	scale(nums, false)
	var head []int
	head = nums[:2]
	fmt.Println(nums, head)
}
