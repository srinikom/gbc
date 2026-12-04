package main

// Node is a list node that main shares between two variables.
type Node struct {
	val int
}

// Inventory holds items.
type Inventory struct {
	items []int
}

// At returns a pointer to item i, which the caller updates in place.
func (inv *Inventory) At(i int) *int {
	return &inv.items[i]
}
