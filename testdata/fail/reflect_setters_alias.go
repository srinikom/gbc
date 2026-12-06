package main

// Go reflect setters are translated to GBC's affine reflect.MutValue
// (docs/design/0057-reflect-mutvalue.md decision 9 and invariants I1-I3;
// M64 T2): Go programs that keep two settable Values of one place, or
// use a value while a settable Value of it lives, are rejected by the
// borrow checker, not translated into aliasing.

import (
	"fmt"
	"reflect"
)

type T struct {
	N    int
	Tags []string
}

func twoRoots() {
	x := 1
	a := reflect.ValueOf(&x).Elem()
	b := reflect.ValueOf(&x).Elem() // ERROR borrow "cannot borrow x as mutable more than once at a time"
	a.SetInt(2)
	b.SetInt(3)
}

func childAndParent() {
	var t T
	v := reflect.ValueOf(&t).Elem()
	f := v.Field(0)
	v.Field(0).SetInt(1) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	f.SetInt(2)
}

func targetWhileSet() {
	var t T
	v := reflect.ValueOf(&t).Elem()
	fmt.Println(t.N) // ERROR borrow "cannot use t.N because it is mutably borrowed"
	v.Field(0).SetInt(1)
}

func shrinkWhileElement() {
	t := T{Tags: []string{"a"}}
	v := reflect.ValueOf(&t).Elem()
	e := v.Field(1).Index(0)
	v.Field(1).SetLen(0) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	e.SetString("b")
}

func readerWhileSet() {
	t := T{N: 1}
	r := reflect.ValueOf(t)
	v := reflect.ValueOf(&t).Elem() // ERROR borrow "cannot borrow t as mutable because it is also borrowed as shared"
	v.Field(0).SetInt(2)
	fmt.Println(r.Field(0).Int())
}

func main() {
	twoRoots()
	childAndParent()
	targetWhileSet()
	shrinkWhileElement()
	readerWhileSet()
}
