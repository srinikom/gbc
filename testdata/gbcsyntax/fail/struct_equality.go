//go:build gbc

package main

// Struct and array equality (docs/design/0063-translator-corpus-gaps-2.md
// decision 6) needs every field and element comparable and no
// destructor; the error names what is not.

import "fmt"

type list struct {
	name  string
	items []int
}

type index struct{ m map[string]int }

type hook struct{ f *func() }

type res struct{ id int }

func (r mut[res]) Drop() { fmt.Println("drop", r.id) }

type wrap struct {
	n int
	r res
}

func main() {
	a, b := list{name: "a"}, list{name: "a"}
	fmt.Println(a == b) // ERROR type "invalid operation: a == b (type list is not comparable: field items has type []int)"
	i, j := index{}, index{}
	fmt.Println(i != j) // ERROR type "(type index is not comparable: field m has type map[string]int)"
	var h, k hook
	fmt.Println(h == k) // ERROR type "(type hook is not comparable: field f has type *func())"
	r, s := res{1}, res{2}
	fmt.Println(r == s) // ERROR type "(type res is not comparable: res has a destructor)"
	w, x := wrap{r: res{3}}, wrap{r: res{4}}
	fmt.Println(w == x) // ERROR type "(type wrap is not comparable: field r (type res): res has a destructor)"
	switch a { // ERROR type "cannot switch on a (type list is not comparable: field items has type []int)"
	}
}
