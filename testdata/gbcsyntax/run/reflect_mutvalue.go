//go:build gbc

package main

// reflect.MutValue (docs/design/0057-reflect-mutvalue.md; M64 T1): an
// exclusive borrow made by MutValueOf(mut(x)) (Go's ValueOf(&x)), whose
// navigation consumes it or goes through Reborrow, and whose setters
// destroy what they overwrite (strings, slices, maps and boxes freed,
// Drop run once). New, Zero, MakeSlice and MakeMap return owned anys.
// The equivalent Go program is at the end; it prints Drop's lines where
// GBC destroys (go run's output equals this golden). SetFrom clones
// deeply where Go's Set shares; the Go program copies the box by hand.

import (
	"fmt"
	"reflect"
	"strings"
)

type Celsius float64

type Res struct {
	name string
}

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Point struct {
	X, Y int
}

type Scalars struct {
	I8   int8
	I16  int16
	I32  int32
	I64  int64
	I    int
	U8   uint8
	U16  uint16
	U32  uint32
	U64  uint64
	U    uint
	F32  float32
	F64  float64
	Temp Celsius
	OK   bool
	S    string
}

type Doc struct {
	Title  string
	Tags   []string
	Pts    []Point
	Raw    []byte
	Counts map[string]int
	Extra  map[string]any
	Origin *Point
	Any    any
	Grid   [2]int
	hidden int
}

type Owned struct {
	Res    Res
	Bag    []Res
	ByName map[string]Res
	Owner  *Res
}

func dyn(s string) string { return strings.ToUpper(&s) + "!" } // a heap string

func scalars() {
	var s Scalars
	v := reflect.MutValueOf(mut(s)).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Reborrow().Field(i)
		switch f.Kind() {
		case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
			f.SetInt(-200000 - int64(i))
			fmt.Println(f.Type().String(), f.Int(), f.OverflowInt(300))
		case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
			f.SetUint(70000 + uint64(i))
			fmt.Println(f.Type().String(), f.Uint(), f.OverflowUint(300))
		case reflect.Float32, reflect.Float64:
			f.SetFloat(1.1)
			fmt.Println(f.Type().String(), f.Float(), f.OverflowFloat(1e300))
		case reflect.Bool:
			f.SetBool(true)
			fmt.Println(f.Type().String(), f.Bool())
		case reflect.String:
			f.SetString(dyn("first"))
			f.SetString(dyn("second"))
			fmt.Println(f.Type().String(), f.String())
		}
	}
	fmt.Println(s.I8, s.I16, s.U8, s.U16, s.F32, s.F64, s.Temp, s.OK, s.S)
}

func pointerView() {
	var p Point
	pt := reflect.TypeOf(&p)
	v := reflect.MutValueOf(mut(p))
	t := v.Type()
	fmt.Println(v.Kind(), t.Kind(), t.String(), t.Name() == "", t.Elem().String(), t.Elem().Name(), v.IsNil(), v.CanSet(), v.Reborrow().Elem().CanSet())
	fmt.Println(t.Equal(t), t.Elem().Equal(pt), t.Equal(pt))
	e := reflect.IndirectMut(v)
	e.Reborrow().FieldByName(&"Y").SetInt(5)
	fmt.Println(e.FieldByName(&"Z").IsValid(), p)
}

func strs() {
	d := Doc{Title: dyn("old"), Tags: []string{dyn("a"), dyn("b"), dyn("c")}}
	v := reflect.MutValueOf(mut(d)).Elem()
	v.Reborrow().Field(0).SetString(dyn("new"))
	tags := v.Field(1)
	tags.Reborrow().Index(1).SetString(dyn("B"))
	tags.Append(dyn("d"))
	fmt.Println(tags.Len(), tags.Cap() >= 4)
	tags.SetLen(2) // frees "c" and "d"
	fmt.Println(tags.Len(), d.Title, d.Tags)
}

func slices() {
	d := Doc{Pts: make([]Point, 1, 4)}
	v := reflect.MutValueOf(mut(d)).Elem()
	pts := v.Reborrow().Field(2)
	pts.Reborrow().Index(0).Field(1).SetInt(9)
	pts.SetLen(3) // zero points revealed within the capacity
	pts.Reborrow().Index(2).Field(0).SetInt(7)
	pts.SetCap(3)
	fmt.Println(pts.Len(), pts.Cap())
	pts.Append(Point{X: 1, Y: 1}) // grows: reallocates
	fmt.Println(pts.Len(), pts.Cap() >= 4)
	raw := v.Reborrow().Field(3)
	raw.SetBytes([]byte("hello"))
	raw.SetBytes([]byte("bye"))
	grid := v.Reborrow().Field(8)
	grid.Reborrow().Index(1).SetInt(4)
	fmt.Println(grid.CanSet(), grid.Index(0).CanSet())
	tt := v.Reborrow().Field(1).Type()
	s := reflect.MakeSlice(tt, 2, 5)
	sv := reflect.MutValueOf(mut(s)).Elem()
	sv.Reborrow().Index(1).SetString(dyn("x"))
	fmt.Println(sv.Len(), sv.Cap(), sv.IsNil())
	v.Reborrow().Field(1).Set(s)
	e := reflect.MakeSlice(tt, 0, 0)
	ev := reflect.MutValueOf(mut(e)).Elem()
	fmt.Println(ev.Len(), ev.IsNil())
	fmt.Println(d.Pts, string(d.Raw), d.Grid)
	fmt.Printf("%q\n", d.Tags)
}

func maps() {
	d := Doc{}
	v := reflect.MutValueOf(mut(d)).Elem()
	counts := v.Reborrow().Field(4)
	fmt.Println(counts.IsNil())
	counts.Set(reflect.MakeMap(counts.Type()))
	counts.SetMapIndex(dyn("a"), 1)
	counts.SetMapIndex(dyn("b"), 2)
	counts.SetMapIndex(dyn("a"), 10)  // the existing key is kept, the new one freed
	counts.SetMapIndex(dyn("b"), nil) // deletes
	counts.SetMapIndex(dyn("z"), nil) // absent: nothing
	key := dyn("a")
	fmt.Println(counts.Len(), counts.MapIndex(reflect.ValueOf(&key)).Int())
	extra := v.Field(5)
	extra.Set(reflect.MakeMapWithSize(extra.Type(), 4))
	extra.SetMapIndex("n", 1.5)
	extra.SetMapIndex("s", dyn("str"))
	extra.SetMapIndex("l", []any{1, "two"})
	extra.SetMapIndex("s", true) // the old string freed
	fmt.Println(d.Counts, d.Extra["n"], d.Extra["s"], d.Extra["l"])
}

func boxes() {
	d := Doc{}
	v := reflect.MutValueOf(mut(d)).Elem()
	origin := v.Field(6)
	fmt.Println(origin.IsNil(), origin.Reborrow().Elem().IsValid())
	n := reflect.New(origin.Type().Elem())
	reflect.MutValueOf(mut(n)).Elem().Field(0).SetInt(3)
	origin.Set(n) // the nil box gets the new one
	origin.Reborrow().Elem().Field(1).SetInt(4)
	fmt.Println(origin.Elem().CanSet(), *d.Origin)
	var p Point
	pv := reflect.MutValueOf(mut(p)).Elem()
	z := reflect.Zero(pv.Type())
	pv.Reborrow().Field(0).SetInt(8)
	pv.Set(z) // a Point moved in
	fmt.Println(p)
}

func ifaces() {
	d := Doc{Any: []int{1, 2}}
	{
		e := reflect.MutValueOf(mut(d)).Elem().Field(7).Elem()
		fmt.Println(e.Kind(), e.CanSet(), e.CanAddr())
		e.Index(1).SetInt(20) // a slice's elements are addressable
	}
	fmt.Println(d.Any)
	reflect.MutValueOf(mut(d)).Elem().Field(7).Set(dyn("now a string")) // the []int freed
	fmt.Println(d.Any)
	reflect.MutValueOf(mut(d)).Elem().Field(7).Set(nil)
	fmt.Println(d.Any == nil)
}

func drops() {
	o := Owned{Res: Res{name: "first"}, Bag: []Res{{name: "b0"}, {name: "b1"}, {name: "b2"}}, Owner: &Res{name: "owner1"}}
	v := reflect.MutValueOf(mut(o)).Elem()
	v.Reborrow().Field(0).Set(Res{name: "second"}) // drop first
	bag := v.Reborrow().Field(1)
	bag.Reborrow().Index(1).Set(Res{name: "B1"}) // drop b1
	bag.SetLen(1)                                // drop B1, b2
	bag.Append(Res{name: "b3"})
	byName := v.Reborrow().Field(2)
	byName.Set(reflect.MakeMap(byName.Type()))
	byName.SetMapIndex("r1", Res{name: "r1"})
	byName.SetMapIndex("r1", Res{name: "r1b"}) // drop r1
	byName.SetMapIndex("r1", nil)             // drop r1b
	v.Reborrow().Field(3).SetZero()           // drop owner1, nil
	fmt.Println(o.Res.name, len(o.Bag), o.Bag[0].name, o.Bag[1].name, len(o.ByName), o.Owner == nil)
	fmt.Println("end of drops")
}

func clones() {
	src := Doc{Title: dyn("src"), Tags: []string{dyn("t")}, Origin: &Point{X: 1}}
	var dst Doc
	sv := reflect.ValueOf(&src)
	dv := reflect.MutValueOf(mut(dst)).Elem()
	dv.Reborrow().Field(0).SetFrom(sv.Field(0))
	dv.Reborrow().Field(1).SetFrom(sv.Field(1))
	dv.Reborrow().Field(6).SetFrom(sv.Field(6))
	dv.Reborrow().Field(7).SetFrom(sv.Field(1)) // into an interface
	dst.Origin.X = 5                            // a deep copy (Go would share)
	fmt.Println(dst.Title, dst.Tags, dst.Origin.X, src.Origin.X, dst.Any)
}

func main() {
	scalars()
	pointerView()
	strs()
	slices()
	maps()
	boxes()
	ifaces()
	drops()
	clones()
}

// The equivalent Go program (go run prints this golden):
//
//	package main
//
//	import (
//		"fmt"
//		"reflect"
//		"strings"
//	)
//
//	type Celsius float64
//
//	type Res struct {
//		name string
//	}
//
//	func (r *Res) Drop() { fmt.Println("drop", r.name) }
//
//	type Point struct {
//		X, Y int
//	}
//
//	type Scalars struct {
//		I8   int8
//		I16  int16
//		I32  int32
//		I64  int64
//		I    int
//		U8   uint8
//		U16  uint16
//		U32  uint32
//		U64  uint64
//		U    uint
//		F32  float32
//		F64  float64
//		Temp Celsius
//		OK   bool
//		S    string
//	}
//
//	type Doc struct {
//		Title  string
//		Tags   []string
//		Pts    []Point
//		Raw    []byte
//		Counts map[string]int
//		Extra  map[string]any
//		Origin *Point
//		Any    any
//		Grid   [2]int
//		hidden int
//	}
//
//	type Owned struct {
//		Res    Res
//		Bag    []Res
//		ByName map[string]Res
//		Owner  *Res
//	}
//
//	func dyn(s string) string { return strings.ToUpper(s) + "!" }
//
//	func scalars() {
//		var s Scalars
//		v := reflect.ValueOf(&s).Elem()
//		for i := 0; i < v.NumField(); i++ {
//			f := v.Field(i)
//			switch f.Kind() {
//			case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
//				f.SetInt(-200000 - int64(i))
//				fmt.Println(f.Type().String(), f.Int(), f.OverflowInt(300))
//			case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
//				f.SetUint(70000 + uint64(i))
//				fmt.Println(f.Type().String(), f.Uint(), f.OverflowUint(300))
//			case reflect.Float32, reflect.Float64:
//				f.SetFloat(1.1)
//				fmt.Println(f.Type().String(), f.Float(), f.OverflowFloat(1e300))
//			case reflect.Bool:
//				f.SetBool(true)
//				fmt.Println(f.Type().String(), f.Bool())
//			case reflect.String:
//				f.SetString(dyn("first"))
//				f.SetString(dyn("second"))
//				fmt.Println(f.Type().String(), f.String())
//			}
//		}
//		fmt.Println(s.I8, s.I16, s.U8, s.U16, s.F32, s.F64, s.Temp, s.OK, s.S)
//	}
//
//	func pointerView() {
//		var p Point
//		pt := reflect.TypeOf(p)
//		v := reflect.ValueOf(&p)
//		t := v.Type()
//		fmt.Println(v.Kind(), t.Kind(), t.String(), t.Name() == "", t.Elem().String(), t.Elem().Name(), v.IsNil(), v.CanSet(), v.Elem().CanSet())
//		fmt.Println(t == t, t.Elem() == pt, t == pt)
//		e := reflect.Indirect(v)
//		e.FieldByName("Y").SetInt(5)
//		fmt.Println(e.FieldByName("Z").IsValid(), p)
//	}
//
//	func strs() {
//		d := Doc{Title: dyn("old"), Tags: []string{dyn("a"), dyn("b"), dyn("c")}}
//		v := reflect.ValueOf(&d).Elem()
//		v.Field(0).SetString(dyn("new"))
//		tags := v.Field(1)
//		tags.Index(1).SetString(dyn("B"))
//		tags.Set(reflect.Append(tags, reflect.ValueOf(dyn("d"))))
//		fmt.Println(tags.Len(), tags.Cap() >= 4)
//		tags.SetLen(2)
//		fmt.Println(tags.Len(), d.Title, d.Tags)
//	}
//
//	func slices() {
//		d := Doc{Pts: make([]Point, 1, 4)}
//		v := reflect.ValueOf(&d).Elem()
//		pts := v.Field(2)
//		pts.Index(0).Field(1).SetInt(9)
//		pts.SetLen(3)
//		pts.Index(2).Field(0).SetInt(7)
//		pts.SetCap(3)
//		fmt.Println(pts.Len(), pts.Cap())
//		pts.Set(reflect.Append(pts, reflect.ValueOf(Point{X: 1, Y: 1})))
//		fmt.Println(pts.Len(), pts.Cap() >= 4)
//		raw := v.Field(3)
//		raw.SetBytes([]byte("hello"))
//		raw.SetBytes([]byte("bye"))
//		grid := v.Field(8)
//		grid.Index(1).SetInt(4)
//		fmt.Println(grid.CanSet(), grid.Index(0).CanSet())
//		tt := v.Field(1).Type()
//		s := reflect.MakeSlice(tt, 2, 5)
//		sv := s
//		sv.Index(1).SetString(dyn("x"))
//		fmt.Println(sv.Len(), sv.Cap(), sv.IsNil())
//		v.Field(1).Set(s)
//		e := reflect.MakeSlice(tt, 0, 0)
//		ev := e
//		fmt.Println(ev.Len(), ev.IsNil())
//		fmt.Println(d.Pts, string(d.Raw), d.Grid)
//		fmt.Printf("%q\n", d.Tags)
//	}
//
//	func maps() {
//		d := Doc{}
//		v := reflect.ValueOf(&d).Elem()
//		counts := v.Field(4)
//		fmt.Println(counts.IsNil())
//		counts.Set(reflect.MakeMap(counts.Type()))
//		counts.SetMapIndex(reflect.ValueOf(dyn("a")), reflect.ValueOf(1))
//		counts.SetMapIndex(reflect.ValueOf(dyn("b")), reflect.ValueOf(2))
//		counts.SetMapIndex(reflect.ValueOf(dyn("a")), reflect.ValueOf(10))
//		counts.SetMapIndex(reflect.ValueOf(dyn("b")), reflect.Value{})
//		counts.SetMapIndex(reflect.ValueOf(dyn("z")), reflect.Value{})
//		key := dyn("a")
//		fmt.Println(counts.Len(), counts.MapIndex(reflect.ValueOf(key)).Int())
//		extra := v.Field(5)
//		extra.Set(reflect.MakeMapWithSize(extra.Type(), 4))
//		extra.SetMapIndex(reflect.ValueOf("n"), reflect.ValueOf(1.5))
//		extra.SetMapIndex(reflect.ValueOf("s"), reflect.ValueOf(dyn("str")))
//		extra.SetMapIndex(reflect.ValueOf("l"), reflect.ValueOf([]any{1, "two"}))
//		extra.SetMapIndex(reflect.ValueOf("s"), reflect.ValueOf(true))
//		fmt.Println(d.Counts, d.Extra["n"], d.Extra["s"], d.Extra["l"])
//	}
//
//	func boxes() {
//		d := Doc{}
//		v := reflect.ValueOf(&d).Elem()
//		origin := v.Field(6)
//		fmt.Println(origin.IsNil(), origin.Elem().IsValid())
//		n := reflect.New(origin.Type().Elem())
//		n.Elem().Field(0).SetInt(3)
//		origin.Set(n)
//		origin.Elem().Field(1).SetInt(4)
//		fmt.Println(origin.Elem().CanSet(), *d.Origin)
//		var p Point
//		pv := reflect.ValueOf(&p).Elem()
//		z := reflect.Zero(pv.Type())
//		pv.Field(0).SetInt(8)
//		pv.Set(z)
//		fmt.Println(p)
//	}
//
//	func ifaces() {
//		d := Doc{Any: []int{1, 2}}
//		{
//			e := reflect.ValueOf(&d).Elem().Field(7).Elem()
//			fmt.Println(e.Kind(), e.CanSet(), e.CanAddr())
//			e.Index(1).SetInt(20)
//		}
//		fmt.Println(d.Any)
//		reflect.ValueOf(&d).Elem().Field(7).Set(reflect.ValueOf(dyn("now a string")))
//		fmt.Println(d.Any)
//		reflect.ValueOf(&d).Elem().Field(7).Set(reflect.Zero(reflect.TypeOf(&d.Any).Elem()))
//		fmt.Println(d.Any == nil)
//	}
//
//	func drops() {
//		o := Owned{Res: Res{name: "first"}, Bag: []Res{{name: "b0"}, {name: "b1"}, {name: "b2"}}, Owner: &Res{name: "owner1"}}
//		v := reflect.ValueOf(&o).Elem()
//		o.Res.Drop()
//		v.Field(0).Set(reflect.ValueOf(Res{name: "second"}))
//		bag := v.Field(1)
//		o.Bag[1].Drop()
//		bag.Index(1).Set(reflect.ValueOf(Res{name: "B1"}))
//		o.Bag[1].Drop()
//		o.Bag[2].Drop()
//		bag.SetLen(1)
//		bag.Set(reflect.Append(bag, reflect.ValueOf(Res{name: "b3"})))
//		byName := v.Field(2)
//		byName.Set(reflect.MakeMap(byName.Type()))
//		byName.SetMapIndex(reflect.ValueOf("r1"), reflect.ValueOf(Res{name: "r1"}))
//		(&Res{name: "r1"}).Drop()
//		byName.SetMapIndex(reflect.ValueOf("r1"), reflect.ValueOf(Res{name: "r1b"}))
//		(&Res{name: "r1b"}).Drop()
//		byName.SetMapIndex(reflect.ValueOf("r1"), reflect.Value{})
//		o.Owner.Drop()
//		v.Field(3).SetZero()
//		fmt.Println(o.Res.name, len(o.Bag), o.Bag[0].name, o.Bag[1].name, len(o.ByName), o.Owner == nil)
//		fmt.Println("end of drops")
//		o.Res.Drop()
//		o.Bag[0].Drop()
//		o.Bag[1].Drop()
//	}
//
//	func clones() {
//		src := Doc{Title: dyn("src"), Tags: []string{dyn("t")}, Origin: &Point{X: 1}}
//		var dst Doc
//		sv := reflect.ValueOf(&src).Elem()
//		dv := reflect.ValueOf(&dst).Elem()
//		dv.Field(0).Set(sv.Field(0))
//		dv.Field(1).Set(sv.Field(1))
//		dv.Field(6).Set(reflect.ValueOf(&Point{X: sv.Field(6).Elem().Field(0).Interface().(int)}))
//		dv.Field(7).Set(sv.Field(1))
//		dst.Origin.X = 5
//		fmt.Println(dst.Title, dst.Tags, dst.Origin.X, src.Origin.X, dst.Any)
//	}
//
//	func main() {
//		scalars()
//		pointerView()
//		strs()
//		slices()
//		maps()
//		boxes()
//		ifaces()
//		drops()
//		clones()
//	}
