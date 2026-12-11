// Go reflect setters GBC's reflect.MutValue cannot express
// (docs/design/0057-reflect-mutvalue.md decision 9; M64 T2): a settable
// Value is a borrow, so it lives in variables and parameters only and
// is returned only by helpers whose result comes from one parameter
// (translate/fail/reflect_helpers.go, 0075 decision 2); it is made only
// by reflect.ValueOf of a pointer or built by a constructor
// (translate/reflect_build.go, 0075); Set from another Value copies (Go
// shares) unless //gbc:clone allows it.
package main

import (
	"fmt"
	"reflect"
)

type T struct {
	N    int
	Tags []string
}

type holder struct{ v reflect.Value }

func inField(t *T) {
	h := holder{v: reflect.ValueOf(t).Elem()}
	h.v.Field(0).SetInt(1) // CANNOT "reflect.Value.SetInt on a Value stored in a field, element or map"
}

func notPointer(t T) {
	reflect.ValueOf(t).Field(0).SetInt(3) // CANNOT "reflect.ValueOf of a non-pointer is set"
}

func appendOther(t, u *T) {
	a := reflect.ValueOf(t).Elem().Field(1)
	b := reflect.ValueOf(u).Elem().Field(1)
	a.Set(reflect.Append(b, reflect.ValueOf("x"))) // CANNOT "reflect.Append of a Value other than the one set"
}

func setFromSettable(t, u *T) {
	a := reflect.ValueOf(t).Elem().Field(1)
	b := reflect.ValueOf(u).Elem().Field(1)
	b.SetLen(0)
	a.Set(b) // CANNOT "reflect.Value.Set from a Value that is also set"
}

func shares(t *T, u T) {
	reflect.ValueOf(t).Elem().Field(1).Set(reflect.ValueOf(u).Field(1)) // CANNOT "Go shares the slices, maps and pointers it holds"
}

func mapArg(m *map[string]int, k reflect.Value) {
	reflect.ValueOf(m).Elem().SetMapIndex(k, reflect.ValueOf(1)) // CANNOT "GBC's SetMapIndex takes owned values"
}

func main() {
	t, u := T{}, T{}
	m := map[string]int{}
	inField(&t)
	notPointer(t)
	appendOther(&t, &u)
	setFromSettable(&t, &u)
	shares(&t, u)
	mapArg(&m, reflect.ValueOf("k"))
	fmt.Println(t, u, m)
}
