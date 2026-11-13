package main

import "fmt"

// Borrow, lifetime, move and mutability errors for maps
// (docs/design/0007-maps.md).

type Res struct{ ID int }

func (r mut[Res]) Drop() {}

func insertShared(r ref[map[string]int]) {
	r["a"] = 1       // ERROR mutability "cannot insert into map *r, which is behind a shared reference"
	delete(r, "a")   // ERROR mutability "cannot delete from map *r"
	r["b"]++         // ERROR mutability "cannot insert into map *r"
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
	for k := range m {
		delete(m, *k) // ERROR borrow "cannot delete from map m because it is borrowed"
	}
	for k, v := range m {
		m[clone(k)] = v + 1 // ERROR borrow "cannot insert into map m because it is borrowed"
	}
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

func moves() {
	names := map[string]string{"x": "y"}
	s := names["x"] // ERROR move "cannot move out of map entry names[\"x\"]"
	_ = s
	rs := map[int]Res{}
	rs[1] = Res{1}
	r := rs[1] // ERROR move "cannot move out of map entry rs[1]"
	_ = r
	m := map[string]int{}
	n := m
	m["a"] = 1 // ERROR move "use of moved value: m"
	key := "k"
	n[key] = 1
	fmt.Println(key) // ERROR move "use of moved value: key"
	var u map[int]int
	f := func() { u[1] = 2 }
	f()
	var w map[int]int
	g := &func() { w[1] = 2 }
	delete(w, 1) // ERROR move "use of moved value: w"
	_ = g
}

func closures() {
	m := map[string]int{}
	add := func(k string) { m[k]++ }
	fmt.Println(len(m)) // ERROR borrow "cannot use m because it is mutably borrowed"
	add("a")
}

func appendAfterMove() {
	s := []int{1}
	t := s
	s = append(s, 2) // ERROR move "use of moved value: s"
	_ = t
}

func main() {}
