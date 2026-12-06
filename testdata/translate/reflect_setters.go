// Go's reflect setters translated to GBC's reflect.MutValue
// (docs/design/0057-reflect-mutvalue.md decision 9; M64 T2): the
// Values that are set, and the variables, parameters and navigation
// they flow through, become MutValue; reflect.ValueOf(&x) becomes
// MutValueOf(mut(x)); a variable navigated again is reborrowed; Set's
// argument becomes the owned value GBC's Set takes (Set(Zero(t)) is
// SetZero, Set(Append(v, ValueOf(x))) is Append(x), Set of a read-only
// Value is SetFrom, a copy, where //gbc:clone allows it).
package main

import (
	"fmt"
	"reflect"
)

type Point struct {
	X, Y int
	Name string
	Tags []string
	Opt  *Point
	Meta map[string]string
}

// bump adds d to every int field of the struct v points into.
func bump(v reflect.Value, d int64) {
	for i := 0; i < v.NumField(); i++ {
		if f := v.Field(i); f.Kind() == reflect.Int {
			f.SetInt(f.Int() + d)
		}
	}
}

func main() {
	p := Point{X: 1, Y: 2, Name: "p"}
	var v reflect.Value
	v = reflect.Indirect(reflect.ValueOf(&p))
	bump(v, 10)
	w := v
	w.FieldByName("Name").SetString("q")
	v.Field(3).Set(reflect.Append(v.Field(3), reflect.ValueOf("t1")))
	tags := v.Field(3)
	tags.Set(reflect.Append(tags, reflect.ValueOf("t2")))
	opt := v.Field(4)
	opt.Set(reflect.New(opt.Type().Elem()))
	opt.Elem().Field(0).SetInt(7)
	meta := v.Field(5)
	meta.Set(reflect.MakeMap(meta.Type()))
	meta.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf("v"))
	meta.SetMapIndex(reflect.ValueOf("gone"), reflect.ValueOf("x"))
	meta.SetMapIndex(reflect.ValueOf("gone"), reflect.Value{})
	fmt.Println(p.X, p.Y, p.Name, p.Tags, p.Opt.X, p.Meta)

	src := Point{Name: "src", Tags: []string{"s"}}
	dst := reflect.ValueOf(&p).Elem()
	//gbc:clone
	dst.Field(2).Set(reflect.ValueOf(src).Field(2)) // a string: the copy is not observable
	dst.Field(4).Set(reflect.Zero(dst.Field(4).Type()))
	fmt.Println(p.Name, p.Opt == nil, src.Name)

	n := 5
	reflect.ValueOf(&n).Elem().SetInt(6)
	fmt.Println(n, reflect.ValueOf(n).Int())
}
