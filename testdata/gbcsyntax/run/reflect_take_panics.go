//go:build gbc

package main

// What reflect.MutValue.Take refuses at run time
// (docs/design/0075-reflect-build-then-store.md decision 1 (B); M92
// T1): only a settable place of a creatable type (zero value all zero
// bytes, no Drop, no reference, not an interface) is moved out, with
// Set's checks and messages; the pointer view of a variable other than
// an any is refused. A refused Take leaves the place as it was.

import (
	"fmt"
	"reflect"
)

type Res struct {
	name string
}

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type View[a lifetime] struct {
	R ref[int, a]
	N int
}

type Holder struct {
	N      int
	Res    Res
	hidden int
	Any    any
}

func try(name string, f func()) {
	defer func() {
		fmt.Println(name+":", recover())
	}()
	f()
}

func main() {
	h := Holder{N: 1, Res: Res{name: "kept"}, hidden: 2, Any: 3}
	try("drop type", func() { reflect.MutValueOf(mut(h)).Elem().Field(1).Take() })
	try("unexported", func() { reflect.MutValueOf(mut(h)).Elem().Field(2).Take() })
	try("interface", func() { reflect.MutValueOf(mut(h)).Elem().Field(3).Take() })
	try("pointer view of a struct", func() { reflect.MutValueOf(mut(h)).Take() })
	try("not addressable", func() { reflect.MutValueOf(mut(h)).Elem().Field(3).Elem().Take() })

	n := 5
	v := View{R: &n, N: 6}
	try("reference field", func() { reflect.MutValueOf(mut(v)).Elem().Field(0).Take() })
	try("through a reference", func() { reflect.MutValueOf(mut(v)).Elem().Field(0).Elem().Take() })
	try("struct with a reference", func() { reflect.MutValueOf(mut(v)).Elem().Take() })
	try("an any's value", func() {
		var a any = 7
		x := reflect.MutValueOf(mut(a)).Elem().Take() // an int place: taken
		fmt.Println("taken:", x, "a after Take:", a)
	})

	var none any
	try("nil any", func() { reflect.MutValueOf(mut(none)).Take() })
	fmt.Println(h.N, h.Res.name, h.hidden, h.Any, *v.R, v.N)
}
