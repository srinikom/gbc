// A caller using its settable reflect.Value while a helper's result,
// which borrows it, is still used (docs/design/0075-reflect-build-then-store.md
// decision 2 (B); M92 T3): Go lets two Values reach one place, GBC's
// MutValue result borrows the argument until its last use.
package main

import (
	"fmt"
	"reflect"
)

type In struct{ N int }

type T struct {
	P *In
	S string
}

func indirect(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Ptr {
		return v
	}
	if v.IsNil() {
		v.Set(reflect.New(v.Type().Elem()))
	}
	return indirect(reflect.Indirect(v))
}

func main() {
	var t T
	rv := reflect.ValueOf(&t).Elem()
	p := indirect(rv.Field(0))
	rv.Field(1).SetString("s") // CANNOT "cannot borrow rv as mutable more than once at a time"
	p.Field(0).SetInt(1)
	fmt.Println(t.P.N, t.S)
}
