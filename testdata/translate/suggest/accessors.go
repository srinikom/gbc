package main

// Directive suggestions (M48 T4): a method returning a pointer or a
// sub-slice into its receiver suggests //gbc:result borrows(receiver)
// above the method.

import "fmt"

type Item struct {
	name string
	qty  int
}

type Inventory struct{ items []Item }

func (inv *Inventory) At(i int) *Item {
	return &inv.items[i] // CANNOT "add //gbc:result borrows(inv) above line 16 to return a borrow of inv"
}

func (inv *Inventory) Rest() []Item {
	return inv.items[1:] // CANNOT "add //gbc:result borrows(inv) above line 20 to return a borrow of inv"
}

func main() {
	inv := &Inventory{items: []Item{{"apple", 3}, {"pear", 5}}}
	inv.At(1).qty += 10
	fmt.Println(inv.At(1).qty)
	fmt.Println(len(inv.Rest()))
}
