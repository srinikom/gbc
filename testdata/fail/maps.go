package main

import "fmt"

// Borrow, lifetime, move and mutability errors for maps
// (docs/design/0007-maps.md). Borrows of map entries (&m[k], mut(m[k]))
// and mutable ranges over a map, which Go cannot write:
// gbcsyntax/fail/maps_gbc.go.

type Res struct{ ID int }

//gbc:drop
func (r *Res) Drop() {}

//gbc:param r=ref
func insertShared(r map[string]int) {
	r["a"] = 1     // ERROR mutability "cannot insert into map *r, which is behind a shared reference"
	delete(r, "a") // ERROR mutability "cannot delete from map *r"
	r["b"]++       // ERROR mutability "cannot insert into map *r"
}

func rangeMutation() {
	m := map[string]int{"a": 1, "b": 2}
	for k := range m {
		delete(m, k) // ERROR borrow "cannot delete from map m because it is borrowed"
	}
	for k, v := range m {
		m[k] = v + 1 // ERROR borrow "cannot insert into map m because it is borrowed"
	}
}

func moves() {
	names := map[string]string{"x": "y"}
	//gbc:move
	s := names["x"] // ERROR move "cannot move out of map entry names[\"x\"]"
	_ = s
	rs := map[int]Res{}
	rs[1] = Res{1}
	//gbc:move
	r := rs[1] // ERROR move "cannot move out of map entry rs[1]"
	_ = r
	m := map[string]int{}
	//gbc:move
	n := m
	m["a"] = 1 // ERROR move "use of moved value: m"
	key := "k"
	//gbc:move
	n[key] = 1
	fmt.Println(key) // ERROR move "use of moved value: key"
	var u map[int]int
	f := func() { u[1] = 2 }
	f()
	var w map[int]int
	//gbc:move
	g := func() { w[1] = 2 }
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
	//gbc:move
	t := s
	s = append(s, 2) // ERROR move "use of moved value: s"
	_ = t
}

func main() {}
