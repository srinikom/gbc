// Helpers returning a settable reflect.Value GBC cannot translate
// (docs/design/0075-reflect-build-then-store.md decision 2 (B); M92 T3):
// a translated function returns reflect.MutValue[a] only when its result
// comes from one parameter. A result reflecting a local, a value the
// helper builds, either of two parameters, or a Value made by a method
// that is not navigation (toml's v.Addr(), M106) is reported, and so is
// a setter Go refuses on a reflect.Zero result reached through a helper.
package main

import (
	"fmt"
	"reflect"
)

type T struct{ N, M int }

func ofLocal() reflect.Value { // CANNOT "ofLocal returns a reference to local x: the settable reflect.Value it returns borrows x"
	x := T{}
	return reflect.ValueOf(&x).Elem()
}

func built(t reflect.Type) reflect.Value { // CANNOT "built returns a settable reflect.Value of the value reflect.New builds in it"
	return reflect.New(t).Elem()
}

func pick(a, b reflect.Value, first bool) reflect.Value { // CANNOT "pick returns a settable reflect.Value derived from more than one parameter (a or b)"
	if first {
		return a
	}
	return b
}

func viaAddr(v reflect.Value) reflect.Value { // CANNOT "viaAddr returns a reflect.Value that is set, and the one it returns at line 35 (v.Addr()) is not reached from one of its parameters"
	if v.Kind() != reflect.Ptr && v.CanSet() {
		return v.Addr() // CANNOT "a reflect.Value made by this call is set"
	}
	return v
}

func zeroThrough() {
	z := indirect(reflect.Zero(reflect.TypeOf(0)))
	z.SetInt(1) // CANNOT "reflect.Value.SetInt on the Value of reflect.Zero: Go panics (using unaddressable value)"
	fmt.Println(z.Int())
}

func indirect(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Ptr {
		return v
	}
	return indirect(v.Elem())
}

func main() {
	t, u := T{}, T{}
	ofLocal().Field(0).SetInt(1)
	built(reflect.TypeOf(t)).Field(0).SetInt(2)
	pick(reflect.ValueOf(&t).Elem(), reflect.ValueOf(&u).Elem(), true).Field(1).SetInt(3)
	viaAddr(reflect.ValueOf(&t).Elem()).Elem().Field(0).SetInt(4)
	zeroThrough()
	fmt.Println(t, u)
}
