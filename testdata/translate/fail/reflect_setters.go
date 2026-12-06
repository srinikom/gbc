// Go reflect setters GBC's reflect.MutValue cannot express
// (docs/design/0057-reflect-mutvalue.md decision 9; M64 T2): a settable
// Value is a borrow, so it lives in variables and parameters only and
// is not returned; it is made only by reflect.ValueOf of a pointer;
// constructors return owned anys, used only as Set's argument; Set from
// another Value copies (Go shares) unless //gbc:clone allows it.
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

func target(t *T) reflect.Value { // CANNOT "target returns a reflect.Value that is set"
	return reflect.ValueOf(t).Elem()
}

func returned(t *T) {
	target(t).Field(0).SetInt(2)
}

func notPointer(t T) {
	reflect.ValueOf(t).Field(0).SetInt(3) // CANNOT "reflect.ValueOf of a non-pointer is set"
}

func fromNew() {
	v := reflect.New(reflect.TypeOf(0)) // CANNOT "reflect.New's result is navigated and set"
	v.Elem().SetInt(4)
	fmt.Println(v.Elem().Int())
}

func makerOutside(t *T) {
	s := reflect.MakeSlice(reflect.TypeOf([]string{}), 1, 1) // CANNOT "reflect.MakeSlice outside reflect.Value.Set"
	reflect.ValueOf(t).Elem().Field(1).Set(s) // CANNOT "reflect.Value.Set from another Value"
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

func mixedDecl(t *T, u T) {
	var a, b reflect.Value = reflect.ValueOf(t).Elem(), reflect.ValueOf(u) // CANNOT "settable and read-only reflect.Values declared together"
	a.Field(0).SetInt(b.Field(0).Int())
}

func main() {
	t, u := T{}, T{}
	m := map[string]int{}
	inField(&t)
	returned(&t)
	notPointer(t)
	fromNew()
	makerOutside(&t)
	appendOther(&t, &u)
	setFromSettable(&t, &u)
	shares(&t, u)
	mapArg(&m, reflect.ValueOf("k"))
	mixedDecl(&t, u)
	fmt.Println(t, u, m)
}
