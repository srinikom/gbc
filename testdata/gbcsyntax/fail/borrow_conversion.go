//go:build gbc

package main

// Borrow conversions ref[T](r) and mut[T](r)
// (docs/design/0044-consuming-receivers.md decision 6): the result
// borrows what r borrows, and a mut reference moves into the conversion.
// Type rules: borrow_conversion_types.go.

import "fmt"

type P struct{ Age int }

type byAge []P

func (s ref[byAge]) Len() int      { return len(s) }
func (s mut[byAge]) Swap(i, j int) { s[i], s[j] = s[j], s[i] }

func useWhileMut() {
	people := []P{{3}, {1}}
	r := mut[byAge](mut(people))
	fmt.Println(len(people)) // ERROR borrow "cannot use people because it is mutably borrowed"
	r.Swap(0, 1)
}

func writeWhileShared() {
	people := []P{{3}, {1}}
	r := ref[byAge](&people)
	people[0] = P{9} // ERROR borrow "cannot assign to people[_] because it is borrowed"
	fmt.Println(r.Len())
}

func mutTwice(m mut[[]P]) {
	r := mut[byAge](m)
	m[0] = P{1} // ERROR borrow "cannot assign to m[_] because it is borrowed"
	r.Swap(0, 1)
}

func outlives() ref[byAge] {
	people := []P{{3}}
	return ref[byAge](&people) // ERROR lifetime "cannot return a reference to local variable people"
}

func storedPastDeath() {
	var keep ref[byAge]
	{
		people := []P{{3}}
		keep = ref[byAge](&people) // ERROR lifetime "people does not live long enough"
	}
	fmt.Println(keep.Len())
}

func movedWhileBorrowed() {
	people := []P{{3}}
	r := ref[byAge](&people)
	other := people // ERROR borrow "cannot move out of people because it is borrowed"
	fmt.Println(r.Len(), len(other))
}

func main() {}
