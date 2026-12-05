package main

// A reflect.Value borrows the value it reflects, and every Value made
// from it (a field, an element, a map entry) borrows it too
// (docs/design/0038-type-descriptors.md, amendment A2; M42 T3): the
// value cannot be written, moved or dropped while one is used.

import (
	"fmt"
	"reflect"
)

type T struct {
	Name string
	Tags []string
}

func main() {
	t := T{Name: "bob", Tags: []string{"a"}}
	v := reflect.ValueOf(t)
	t.Tags = nil // ERROR borrow "cannot assign to t.Tags because it is borrowed"
	fmt.Println(v.Field(1).Len())

	u := T{Tags: []string{"b"}}
	e := reflect.ValueOf(u).Field(1).Index(0)
	u.Tags = append(u.Tags, "c") // ERROR borrow "because it is borrowed"
	fmt.Println(e.String())

	w := T{Name: "w"}
	f := reflect.ValueOf(w).Field(0)
	moved := w // ERROR borrow "cannot move out of w because it is borrowed"
	fmt.Println(f.String(), moved.Name)
}
