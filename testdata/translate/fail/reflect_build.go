// Values built by reflect that GBC cannot move into their target
// (docs/design/0075-reflect-build-then-store.md; M92 T2): a built Value
// used after it is stored (Go shares it, GBC moved it), stored twice,
// stored into itself; setters Go refuses on MakeMap, MakeSlice and Zero
// results (unaddressable); a built value assigned to a variable of an
// outer block; a store from another function's parameter keeps 0057's
// report.
package main

import (
	"fmt"
	"reflect"
)

type T struct {
	N    int
	Tags []string
	Next *T
}

func usedAfterStore(t *T) {
	v := reflect.ValueOf(t).Elem()
	x := reflect.New(v.Type())
	v.Field(2).Set(x)
	x.Elem().Field(0).SetInt(1) // CANNOT "x is used after the value reflect.New built was stored by Set (line 24)"
}

func storedTwice(t, u *T) {
	x := reflect.New(reflect.TypeOf(*t))
	reflect.ValueOf(t).Elem().Field(2).Set(x)
	reflect.ValueOf(u).Elem().Field(2).Set(x) // CANNOT "x is used after the value reflect.New built was stored by Set"
}

func intoItself() {
	x := reflect.New(reflect.TypeOf(T{}))
	x.Elem().Field(2).Set(x) // CANNOT "reflect.Value.Set of a value built by reflect into itself"
}

func zeroSet() {
	z := reflect.Zero(reflect.TypeOf(0))
	z.SetInt(1) // CANNOT "reflect.Value.SetInt on the Value of reflect.Zero: Go panics (using unaddressable value)"
	fmt.Println(z.Int())
}

func sliceLen(t *T) {
	s := reflect.MakeSlice(reflect.TypeOf(t.Tags), 0, 4)
	s.SetLen(2) // CANNOT "reflect.Value.SetLen on the Value of reflect.MakeSlice"
	reflect.ValueOf(t).Elem().Field(1).Set(s)
}

func outerBlock(t *T) {
	var x reflect.Value
	if t.Next == nil {
		x = reflect.New(reflect.TypeOf(*t)) // CANNOT "reflect.New's result is assigned to x, declared in an outer block"
	}
	x.Elem().Field(0).SetInt(3)
	reflect.ValueOf(t).Elem().Field(2).Set(x) // CANNOT "reflect.Value.Set from a Value that is also set"
}

func store(dst, src reflect.Value) {
	dst.Set(src) // CANNOT "Go shares the slices, maps and pointers it holds"
}

func fromParam(t *T) {
	x := reflect.New(reflect.TypeOf(*t)) // CANNOT "reflect.New outside reflect.Value.Set"
	store(reflect.ValueOf(t).Elem().Field(2), x)
}

func main() {
	t, u := T{}, T{}
	usedAfterStore(&t)
	storedTwice(&t, &u)
	intoItself()
	zeroSet()
	sliceLen(&t)
	outerBlock(&t)
	fromParam(&t)
	fmt.Println(t.N, u.N)
}
