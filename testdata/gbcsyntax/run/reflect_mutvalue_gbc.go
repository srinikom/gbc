//go:build gbc

package main

// What reflect.MutValue refuses where Go's reflect would not
// (docs/design/0057-reflect-mutvalue.md decisions 5-7; M64 T1): values
// are created only from all zero bytes (no Drop, no reference), nothing
// is written through or replaces a reference, a non-empty interface is
// not converted to, a type without a clone is not copied, a nil
// interface variable lends no value. A refused call drops the owned
// arguments it was given (the unwinding destroys them).

import (
	"errors"
	"fmt"
	"reflect"
)

type Res struct {
	name string
}

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Holder struct {
	N   int
	Res Res
	Bag []Res
	Err error
}

type View[a lifetime] struct {
	R ref[int, a]
	M mut[int, a]
	N int
}

func try(name string, f func()) {
	defer func() {
		fmt.Println(name+":", recover())
	}()
	f()
}

func main() {
	h := Holder{Res: Res{name: "kept"}, Bag: []Res{{name: "b0"}}}
	r := Res{name: "probe"}
	rt := reflect.TypeOf(&r)
	try("new", func() { reflect.New(rt) })
	try("zero", func() { reflect.Zero(rt) })
	try("makeslice", func() { reflect.MakeSlice(reflect.TypeOf(&h.Bag), 1, 1) })
	try("makeslice cap", func() {
		s := reflect.MakeSlice(reflect.TypeOf(&h.Bag), 0, 4)
		fmt.Println(reflect.MutValueOf(mut(s)).Elem().Cap())
	})
	try("new pointer", func() { reflect.New(reflect.MutValueOf(mut(h)).Type()) })
	try("setzero", func() { reflect.MutValueOf(mut(h)).Elem().Field(1).SetZero() })
	try("setlen", func() { reflect.MutValueOf(mut(h)).Elem().Field(2).SetLen(1) })
	try("setlen grow", func() {
		b := reflect.MutValueOf(mut(h)).Elem().Field(2)
		b.Append(Res{name: "b1"})
		b.Reborrow().SetLen(1) // drop b1: shrinking is always allowed
		b.SetLen(2)
	})
	try("set mismatch", func() { reflect.MutValueOf(mut(h)).Elem().Field(0).Set(Res{name: "unwound"}) })
	try("set interface", func() { reflect.MutValueOf(mut(h)).Elem().Field(3).Set(errors.New("e")) })
	try("setfrom", func() {
		other := Res{name: "other"}
		reflect.MutValueOf(mut(h)).Elem().Field(1).SetFrom(reflect.ValueOf(&other))
	})

	n, m := 1, 2
	v := View{R: &n, M: mut(m), N: 3}
	try("through ref", func() {
		f := reflect.MutValueOf(mut(v)).Elem().Field(0).Elem()
		fmt.Println(f.Kind(), f.CanSet(), f.CanAddr(), f.Int())
		f.SetInt(10)
	})
	try("through mut", func() { reflect.MutValueOf(mut(v)).Elem().Field(1).Elem().SetInt(20) })
	try("replace ref", func() { reflect.MutValueOf(mut(v)).Elem().Field(0).SetZero() })
	try("plain field", func() { reflect.MutValueOf(mut(v)).Elem().Field(2).SetInt(30) })
	fmt.Println(*v.R, *v.M, v.N)

	var a any
	mv := reflect.MutValueOf(mut(a))
	fmt.Println("nil any:", mv.IsValid(), mv.Kind())
	a = map[string]any{"x": 1}
	mm := reflect.MutValueOf(mut(a)).Elem()
	mm.Reborrow().SetMapIndex("y", "two")
	mm.SetMapIndex("x", nil) // nil deletes, also for interface values
	fmt.Println(a)
	fmt.Println(h.N, h.Res.name, len(h.Bag), h.Bag[0].name)
}
