package main

import "fmt"

type Item struct {
	name string
	qty  int
}

// A pointer into a slice element outlives the call in Go.
func find(items []Item, name string) *Item {
	for i := range items {
		if items[i].name == name {
			return &items[i] // CANNOT "cannot outlive a borrow"
		}
	}
	return nil
}

// A sort comparator that uses its indexes for something else.
func main() {
	items := []Item{{"a", 1}, {"b", 2}}
	if it := find(items, "b"); it != nil {
		it.qty++
	}
	fmt.Println(items)
}
