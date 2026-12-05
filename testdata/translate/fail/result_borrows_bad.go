// //gbc:result borrows(x) misuse (M48 T13): a nil result (GBC
// references are never nil), a result from another parameter, a value
// receiver, and a source that is also stored.
package main

import "fmt"

type Item struct{ qty int }

type Inventory struct{ items []Item }

//gbc:result borrows(inv)
func (inv *Inventory) Find(q int) *Item {
	for i := range inv.items {
		if inv.items[i].qty == q {
			return &inv.items[i]
		}
	}
	return nil // CANNOT "Find's result borrows inv (//gbc:result) and cannot be nil"
}

//gbc:result borrows(a)
func either(a, b []Item, first bool) *Item {
	if first {
		return &a[0]
	}
	return &b[0] // CANNOT "&b[0] is not data of a (//gbc:result borrows(a))"
}

//gbc:result borrows(a, b)
func third(a, b, c []Item, k int) *Item {
	switch k {
	case 0:
		return &a[0]
	case 1:
		return &b[0]
	}
	return &c[0] // CANNOT "&c[0] is not data of a or b (//gbc:result borrows(a, b))"
}

//gbc:result borrows(inv) // CANNOT "//gbc:result borrows(inv): inv is not a pointer, slice or map"
func (inv Inventory) First() *Item { return &inv.items[0] }

//gbc:result borrows(inv) // CANNOT "//gbc:result borrows(inv): inv is also stored or reassigned in Last"
func (inv *Inventory) Last(seen *[]*Inventory) *Item {
	*seen = append(*seen, inv)
	return &inv.items[len(inv.items)-1]
}

func main() {
	inv := &Inventory{items: []Item{{1}, {2}}}
	fmt.Println(inv.Find(2), either(inv.items, inv.items, true), third(inv.items, inv.items, inv.items, 2), inv.First(), inv.Last(&[]*Inventory{}))
}
