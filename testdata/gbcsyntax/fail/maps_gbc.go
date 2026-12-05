//go:build gbc

package main

import "fmt"

// Split from fail/maps.go (M53 T6): borrows of map entries (&m[k],
// mut(m[k])) and a mutable range over a map's values. Go cannot take the
// address of a map element, and its range variables are copies. The
// entries here are ints, which Go input copies; entries holding pointers
// or slices are borrowed in Go since M59 (testdata/fail/map_entry_borrows.go).

func insertShared(r ref[map[string]int]) {
	p := mut(r["c"]) // ERROR mutability "cannot borrow *r as mutable, as it is behind a shared reference"
	_ = p
}

func returnsEntry(m ref[map[string]int]) ref[int] { return &m["a"] } // ok: borrows *m

func returnsLocal() ref[int] {
	m := map[string]int{}
	return &m["a"] // ERROR lifetime "cannot return a reference to local variable m"
}

func entryBorrows() {
	m := map[string]int{"a": 1}
	r := &m["a"]
	m["b"] = 2 // ERROR borrow "cannot insert into map m because it is borrowed"
	fmt.Println(*r)

	p := mut(m["a"])
	fmt.Println(m["b"]) // ERROR borrow "cannot borrow m as shared because it is also borrowed as mutable"
	*p = 1

	q := mut(m["a"])
	delete(m, "a") // ERROR borrow "cannot delete from map m because it is borrowed"
	*q = 2

	s := &m["a"]
	m["a"]++ // ERROR borrow "cannot insert into map m because it is borrowed"
	_ = *s

	m2 := map[string]int{}
	t := &m2["x"]
	n := m2 // ERROR borrow "cannot move out of m2 because it is borrowed"
	_, _ = *t, n
}

func rangeMutation() {
	m := map[string]int{"a": 1, "b": 2}
	for _, v := range mut(m) {
		fmt.Println(len(m)) // ERROR borrow "cannot use m because it is mutably borrowed"
		*v = 0
	}
	none := "none"
	keep := &none
	for k := range m {
		keep = k
	}
	m["c"] = 3 // ERROR borrow "cannot insert into map m because it is borrowed"
	fmt.Println(*keep)
}

func main() {}
