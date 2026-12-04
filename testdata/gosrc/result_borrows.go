// //gbc:result borrows(x) (M48 T13, docs/design/0040-go-source-mode.md
// decision 4): accessors returning pointers into a receiver's slice.
// GBC infers this for functions only (0025 decision 3); the directive
// makes At a method with a mut[Item] result borrowing inv, Get one with
// a ref[Item] result and Rest one with a view[Item] result. A function
// like nth needs none: its result borrows only xs, label is not borrowed (TestResultBorrows checks the signatures and runs it
// against go run). largest returns data of xs through *xs (M53 T6).
package main

import "fmt"

type Item struct {
	name string
	qty  int
}

type Inventory struct {
	items []Item
}

// At hands out an element the caller updates in place.
//
//gbc:result borrows(inv)
func (inv *Inventory) At(i int) *Item {
	return &inv.items[i]
}

// Get hands out an element for reading.
//
//gbc:result borrows(inv)
func (inv *Inventory) Get(i int) *Item { return &inv.items[i] }

// Rest is every element after the first.
//
//gbc:result borrows(inv)
func (inv *Inventory) Rest() []Item { return inv.items[1:] }

// nth returns the element at the label's length. It needs no directive:
// inference already sees that the result borrows only xs (a directive
// here would be stale, M48 T3).
func nth(xs []Item, label string) *Item {
	fmt.Println("nth", label)
	return &xs[len(label)]
}

// largest returns the largest element of the slice xs points to, kept in
// a local while it looks: data of xs through *xs.
//
//gbc:result borrows(xs)
func largest(xs *[]int) *int {
	best := &(*xs)[0]
	for i := range *xs {
		if (*xs)[i] > *best {
			best = &(*xs)[i]
		}
	}
	return best
}

func main() {
	inv := &Inventory{items: []Item{{"apple", 3}, {"pear", 5}, {"fig", 1}}}
	inv.At(0).qty--
	it := inv.At(1)
	it.qty += 10
	fmt.Println(inv.Get(1).name, inv.Get(1).qty)
	total := 0
	for _, x := range inv.Rest() {
		total += x.qty
	}
	fmt.Println(total)
	label := "ab"
	p := nth(inv.items, label)
	label = "abc"
	p.qty *= 2
	fmt.Println(label, inv.items)
	nums := []int{3, 9, 4}
	big := largest(&nums)
	fmt.Println(*big)
	nums = append(nums, 10)
	fmt.Println(*largest(&nums))
	fmt.Println(nums)
}
