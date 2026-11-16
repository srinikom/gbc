package main

// Search functions returning a pointer to an element or nil (M23,
// docs/design/0025-translator-lifetimes.md decision 4): they return an
// index and a found flag, and their callers index the slice they passed.

import "fmt"

type Item struct {
	name string
	qty  int
}

func find(items []Item, name string) *Item {
	for i := range items {
		if items[i].name == name {
			return &items[i]
		}
	}
	return nil
}

func firstNeg(xs []int) *int {
	for i, x := range xs {
		if x < 0 {
			return &xs[i]
		}
	}
	return nil
}

func (it *Item) bump(n int) { it.qty += n }

func restock(items []Item, name string, n int) bool {
	p := find(items, name)
	if p == nil {
		return false
	}
	p.bump(n)
	return true
}

func main() {
	items := []Item{{"apple", 3}, {"pear", 0}, {"plum", 7}}
	if it := find(items, "pear"); it != nil {
		it.qty += 10
	}
	if it := find(items, "kiwi"); it != nil {
		fmt.Println("unexpected", it.name)
	} else {
		fmt.Println("no kiwi")
	}
	p := find(items, "plum")
	if p == nil {
		return
	}
	fmt.Println(p.name, p.qty)
	p.qty--
	fmt.Println(restock(items, "apple", 2), restock(items, "fig", 1))
	fmt.Println(items)

	xs := []int{4, 8, -3, 5, -1}
	for {
		n := firstNeg(xs)
		if n == nil {
			break
		}
		*n = -*n * 10
	}
	fmt.Println(xs)
}
