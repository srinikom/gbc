//go:build gbc

package main

// reflect.MutValue (docs/design/0057-reflect-mutvalue.md, invariants
// I1-I3; M64 T1) is an exclusive, affine borrow: no second path to its
// place may be usable while it lives, navigation consumes it or
// reborrows it, setters run only while nothing borrows into the place,
// and a read-only Value never writes (reflect_mutvalue_types.go: what
// the type checker refuses).

import (
	"fmt"
	"reflect"
)

type T struct {
	N    int
	Tags []int
	M    map[string]int
}

func twoReborrows() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	f := v.Reborrow().Field(0)
	g := v.Reborrow().Field(0) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	f.SetInt(1)
	g.SetInt(2)
}

func copyThenUse() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	w := v
	w.Reborrow().Field(0).SetInt(1)
	v.Reborrow().Field(0).SetInt(2) // ERROR move "use of moved value: v"
}

func navigationConsumes() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	f := v.Field(0)
	f.SetInt(1)
	fmt.Println(v.Kind()) // ERROR move "use of moved value: v"
}

func parentWhileChild() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	f := v.Reborrow().Field(0)
	v.Reborrow().Field(0).SetInt(3) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	f.SetInt(4)
}

func shrinkWhileElementLives() {
	t := T{Tags: []int{1, 2}}
	v := reflect.MutValueOf(mut(t)).Elem()
	e := v.Reborrow().Field(1).Index(0)
	v.Reborrow().Field(1).SetLen(0) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	e.SetInt(9)
}

func setWhileValueLives() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	r := v.Value()
	v.Reborrow().Field(0).SetInt(2) // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
	fmt.Println(r.Field(0).Int())
}

func setWhileInterfaceLives() {
	t := T{Tags: []int{1}}
	v := reflect.MutValueOf(mut(t)).Elem().Field(1)
	i := v.Interface()
	v.SetLen(0) // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
	fmt.Println(i)
}

func setMapWhileEntryLives() {
	t := T{M: map[string]int{"a": 1}}
	v := reflect.MutValueOf(mut(t)).Elem().Field(2)
	k := "a"
	e := v.MapIndex(reflect.ValueOf(&k))
	v.SetMapIndex("b", 2) // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
	fmt.Println(e.Int())
}

func targetWhileBorrowed() {
	var t T
	v := reflect.MutValueOf(mut(t)).Elem()
	fmt.Println(t.N) // ERROR borrow "cannot use t.N because it is mutably borrowed"
	v.Field(0).SetInt(1)
}

func moveTargetWhileBorrowed() {
	t := T{Tags: []int{1}}
	v := reflect.MutValueOf(mut(t)).Elem()
	u := t // ERROR borrow "cannot move out of t because it is borrowed"
	v.Field(0).SetInt(1)
	fmt.Println(u.N)
}

func outlive() reflect.MutValue {
	x := 1
	return reflect.MutValueOf(mut(x)) // ERROR lifetime "cannot return a reference to local variable x"
}

func outliveScope() {
	var v reflect.MutValue
	{
		x := 1
		v = reflect.MutValueOf(mut(x)) // ERROR lifetime "x does not live long enough"
	}
	v.Elem().SetInt(2)
}

func main() {
	twoReborrows()
	copyThenUse()
	navigationConsumes()
	parentWhileChild()
	shrinkWhileElementLives()
	setWhileValueLives()
	setWhileInterfaceLives()
	setMapWhileEntryLives()
	targetWhileBorrowed()
	moveTargetWhileBorrowed()
	outlive()
	outliveScope()
}
