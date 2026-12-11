//go:build gbc

package main

// reflect.MutValue.Take (docs/design/0075-reflect-build-then-store.md
// decision 1 (B), invariants B-I2 and B-I4; M92 T1) consumes the
// MutValue it is called on: no Value derived from a built value is
// usable after the value is moved out, the anchor cannot be stored
// twice, and a built value cannot be stored into itself.

import (
	"fmt"
	"reflect"
)

type Inner struct {
	N    int
	Tags []int
}

type T struct {
	In  Inner
	Box *Inner
}

func derivedAfterStore(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	e := reflect.MutValueOf(mut(n)).Elem()
	f := e.Reborrow().Field(0)
	x := e.Take() // ERROR borrow "cannot move out of e because it is borrowed"
	tv.Field(0).Set(x)
	f.SetInt(2)
}

func usedAfterTake(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	e := reflect.MutValueOf(mut(n)).Elem()
	x := e.Take()
	tv.Field(0).Set(x)
	fmt.Println(e.Kind()) // ERROR move "use of moved value: e"
}

func storedTwice(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	tv.Reborrow().Field(1).Set(n)
	tv.Field(1).Set(n) // ERROR move "use of moved value: n"
}

func takenTwice(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	p := reflect.MutValueOf(mut(n))
	x := p.Take()
	y := p.Take() // ERROR move "use of moved value: p"
	tv.Reborrow().Field(1).Set(x)
	tv.Field(1).Set(y)
}

func storedIntoItself() {
	var in Inner
	n := reflect.New(reflect.TypeOf(&in))
	e := reflect.MutValueOf(mut(n)).Elem()
	e.Reborrow().Field(1).Set(e.Take()) // ERROR borrow "cannot move out of e because it is borrowed"
}

func reborrowAcrossTake(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	e := reflect.MutValueOf(mut(n)).Elem()
	r := e.Reborrow()
	x := e.Take() // ERROR borrow "cannot move out of e because it is borrowed"
	r.Field(0).SetInt(1)
	tv.Field(0).Set(x)
}

func anchorWhileBorrowed(t mut[T]) {
	tv := reflect.MutValueOf(t).Elem()
	n := reflect.New(tv.Reborrow().Field(0).Type())
	e := reflect.MutValueOf(mut(n)).Elem()
	tv.Field(1).Set(n) // ERROR borrow "cannot move out of n because it is borrowed"
	e.Field(0).SetInt(1)
}

func main() {
	var t T
	derivedAfterStore(mut(t))
	usedAfterTake(mut(t))
	storedTwice(mut(t))
	takenTwice(mut(t))
	storedIntoItself()
	reborrowAcrossTake(mut(t))
	anchorWhileBorrowed(mut(t))
}
