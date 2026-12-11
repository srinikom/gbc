//go:build gbc

package main

// reflect.MutValue.Take (docs/design/0075-reflect-build-then-store.md
// decision 1 (B); M92 T1): values built with reflect.New, MakeMap and
// MakeSlice are filled through MutValue and moved into their target with
// Take, at the anchor's Elem (the map entries, the map), at its pointer
// view (the pointer field: the anchor is left nil) and two levels down
// through a helper (a slice element's field). Take leaves the zero value
// behind; every Res built is destroyed exactly once, on a normal return,
// on an early return before the store and on a recovered panic before
// it. The equivalent Go program is at the end.

import (
	"fmt"
	"reflect"
	"sort"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

func (r mut[Res]) Drop() {
	drops.Add(1)
	fmt.Println("drop", r.name)
}

type Inner struct {
	N   int
	Bag []Res
}

type Target struct {
	Name string
	M    map[string]Inner
	P    *Inner
	S    []Inner
}

func fill(v reflect.MutValue, n int64, name string) {
	v.Reborrow().Field(0).SetInt(n)
	v.Field(1).Append(Res{name: name})
}

// bagOf returns element 1's Bag: two levels down, borrowing v.
func bagOf(v reflect.MutValue) reflect.MutValue { return v.Index(1).Field(1) }

func build(t mut[Target], stop string) {
	tv := reflect.MutValueOf(t).Elem()
	mt := tv.Reborrow().Field(1).Type()
	m := reflect.MakeMap(mt)
	mv := reflect.MutValueOf(mut(m)).Elem()
	for i := 0; i < 2; i++ {
		k := "ab"[i : i+1]
		n := reflect.New(mt.Elem())
		e := reflect.MutValueOf(mut(n)).Elem()
		fill(e.Reborrow(), int64(i), "m."+k)
		x := e.Take()
		mv.Reborrow().SetMapIndex(k, x)
		fmt.Println("anchor after Take:", n)
	}
	x := mv.Take()
	tv.Reborrow().Field(1).Set(x)
	fmt.Println("map anchor after Take:", m)

	p := reflect.New(tv.Reborrow().Field(2).Type().Elem())
	pv := reflect.MutValueOf(mut(p))
	fill(pv.Reborrow().Elem(), 7, "p")
	if stop == "ptr" {
		panic("before the pointer store")
	}
	x2 := pv.Take()
	tv.Reborrow().Field(2).Set(x2)
	fmt.Println("pointer anchor after Take is nil:", p == nil)

	s := reflect.MakeSlice(tv.Reborrow().Field(3).Type(), 2, 2)
	sv := reflect.MutValueOf(mut(s)).Elem()
	fill(sv.Reborrow().Index(0), 1, "s0")
	b := bagOf(sv.Reborrow())
	b.Reborrow().Append(Res{name: "s1.a"})
	b.Reborrow().Append(Res{name: "s1.b"})
	bag := b.Take()
	sv.Reborrow().Index(0).Field(1).Set(bag)
	if stop == "slice" {
		return
	}
	x3 := sv.Take()
	tv.Field(3).Set(x3)
}

func show(t ref[Target]) {
	keys := []string{}
	for k := range t.M {
		keys = append(keys, clone(*k))
	}
	sort.Strings(mut(keys))
	for i := range keys {
		fmt.Println(" M", keys[i], t.M[keys[i]].N, len(t.M[keys[i]].Bag))
	}
	if t.P != nil {
		fmt.Println(" P", t.P.N, t.P.Bag[0].name)
	}
	for i := range t.S {
		fmt.Println(" S", i, t.S[i].N, len(t.S[i].Bag))
	}
}

func main() {
	{
		t := Target{Name: "normal"}
		build(mut(t), "")
		show(&t)
		fmt.Println("drops before t's end:", drops.Load())
	}
	fmt.Println("drops:", drops.Load())
	drops.Store(0)
	{
		t := Target{Name: "early"}
		build(mut(t), "slice")
		show(&t)
		fmt.Println("drops before t's end:", drops.Load())
	}
	fmt.Println("drops:", drops.Load())
	drops.Store(0)
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		t := Target{Name: "panic"}
		build(mut(t), "ptr")
	}()
	fmt.Println("drops:", drops.Load())
}

// Equivalent Go program (same output; Go has no Take or destructors:
// take copies the value out and zeroes the place, and "drop" is printed
// where GBC destroys a Res):
//
//	package main
//
//	import (
//		"fmt"
//		"reflect"
//		"sort"
//	)
//
//	var drops int
//
//	type Res struct{ name string }
//
//	func drop(rs []Res) {
//		for _, r := range rs {
//			drops++
//			fmt.Println("drop", r.name)
//		}
//	}
//
//	type Inner struct {
//		N   int
//		Bag []Res
//	}
//
//	type Target struct {
//		Name string
//		M    map[string]Inner
//		P    *Inner
//		S    []Inner
//	}
//
//	// dropTarget prints what GBC destroys at the end of t's scope.
//	func dropTarget(t *Target) {
//		for _, k := range []string{"a", "b"} {
//			drop(t.M[k].Bag)
//		}
//		if t.P != nil {
//			drop(t.P.Bag)
//		}
//		for _, e := range t.S {
//			drop(e.Bag)
//		}
//	}
//
//	func fill(v reflect.Value, n int64, name string) {
//		v.Field(0).SetInt(n)
//		f := v.Field(1)
//		f.Set(reflect.Append(f, reflect.ValueOf(Res{name: name})))
//	}
//
//	func bagOf(v reflect.Value) reflect.Value { return v.Index(1).Field(1) }
//
//	// take is GBC's MutValue.Take: the value moved out, the zero value left.
//	func take(v reflect.Value) reflect.Value {
//		x := reflect.New(v.Type()).Elem()
//		x.Set(v)
//		v.SetZero()
//		return x
//	}
//
//	func build(t *Target, stop string) {
//		tv := reflect.ValueOf(t).Elem()
//		mt := tv.Field(1).Type()
//		m := reflect.MakeMap(mt)
//		for i := 0; i < 2; i++ {
//			k := "ab"[i : i+1]
//			n := reflect.New(mt.Elem())
//			e := n.Elem()
//			fill(e, int64(i), "m."+k)
//			x := take(e)
//			m.SetMapIndex(reflect.ValueOf(k), x)
//			fmt.Println("anchor after Take:", n.Interface())
//		}
//		tv.Field(1).Set(m)
//		fmt.Println("map anchor after Take:", reflect.Zero(mt).Interface())
//
//		p := reflect.New(tv.Field(2).Type().Elem())
//		fill(p.Elem(), 7, "p")
//		if stop == "ptr" {
//			drop(p.Elem().Field(1).Interface().([]Res))
//			panic("before the pointer store")
//		}
//		tv.Field(2).Set(p)
//		fmt.Println("pointer anchor after Take is nil:", true)
//
//		s := reflect.MakeSlice(tv.Field(3).Type(), 2, 2)
//		fill(s.Index(0), 1, "s0")
//		b := bagOf(s)
//		b.Set(reflect.Append(b, reflect.ValueOf(Res{name: "s1.a"})))
//		b.Set(reflect.Append(b, reflect.ValueOf(Res{name: "s1.b"})))
//		bag := take(b)
//		old := s.Index(0).Field(1).Interface().([]Res)
//		s.Index(0).Field(1).Set(bag)
//		drop(old)
//		if stop == "slice" {
//			drop(s.Index(0).Field(1).Interface().([]Res))
//			return
//		}
//		tv.Field(3).Set(s)
//	}
//
//	func show(t *Target) {
//		keys := []string{}
//		for k := range t.M {
//			keys = append(keys, k)
//		}
//		sort.Strings(keys)
//		for i := range keys {
//			fmt.Println(" M", keys[i], t.M[keys[i]].N, len(t.M[keys[i]].Bag))
//		}
//		if t.P != nil {
//			fmt.Println(" P", t.P.N, t.P.Bag[0].name)
//		}
//		for i := range t.S {
//			fmt.Println(" S", i, t.S[i].N, len(t.S[i].Bag))
//		}
//	}
//
//	func main() {
//		{
//			t := Target{Name: "normal"}
//			build(&t, "")
//			show(&t)
//			fmt.Println("drops before t's end:", drops)
//			dropTarget(&t)
//		}
//		fmt.Println("drops:", drops)
//		drops = 0
//		{
//			t := Target{Name: "early"}
//			build(&t, "slice")
//			show(&t)
//			fmt.Println("drops before t's end:", drops)
//			dropTarget(&t)
//		}
//		fmt.Println("drops:", drops)
//		drops = 0
//		func() {
//			t := Target{Name: "panic"}
//			defer func() {
//				fmt.Println("recovered:", recover())
//				dropTarget(&t)
//			}()
//			build(&t, "ptr")
//		}()
//		fmt.Println("drops:", drops)
//	}
