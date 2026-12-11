// "In place or new" reflect.Values GBC cannot translate
// (docs/design/0075-reflect-build-then-store.md decision 3 (B); M92 T4):
// the variable and its target passed to one function (mapstructure's
// decodeMap: across functions stays reported), the variable used after
// its store (GBC moved a new value into the target, Go shares it), and
// a read-only-or-new variable (mapstructure's decodeBasic).
package main

import (
	"fmt"
	"reflect"
)

func fromMap(val, valMap reflect.Value) {
	valMap.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf(1))
	val.Set(valMap) // CANNOT "reflect.Value.Set from a Value that is also set"
}

func decodeMap(val reflect.Value) {
	valMap := val
	if valMap.IsNil() {
		valMap = reflect.MakeMap(val.Type()) // CANNOT "reflect.MakeMap's result is assigned to valMap, declared in an outer block"
	}
	fromMap(val, valMap) // CANNOT "val and valMap may be the same reflect.Value: GBC cannot pass two settable Values of one place to a function"
}

func usedAfter(val reflect.Value) {
	valSlice := val
	if valSlice.IsNil() {
		valSlice = reflect.MakeSlice(val.Type(), 1, 1)
	}
	valSlice.Index(0).SetInt(1)
	val.Set(valSlice)
	valSlice.Index(0).SetInt(2) // CANNOT "valSlice is used after it was stored into val by Set (line 33)"
}

func decodeBasic(val reflect.Value) {
	elem := val.Elem()
	if !elem.CanAddr() {
		cp := reflect.New(elem.Type())
		elem = cp
	}
	elem.Elem().SetInt(3)
	val.Set(elem.Elem()) // CANNOT "reflect.Value.Set from a Value that is also set"
}

func main() {
	var m map[string]int
	decodeMap(reflect.ValueOf(&m).Elem())
	var s []int
	usedAfter(reflect.ValueOf(&s).Elem())
	var p *int
	decodeBasic(reflect.ValueOf(&p).Elem())
	fmt.Println(m, s, p)
}
