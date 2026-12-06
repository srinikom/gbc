//go:build gbc

package main

// reflect.MutValue's run-time checks (docs/design/0057-reflect-mutvalue.md
// decision 6; M64 T1) panic as Go's reflect does, with Go's messages, in
// Go's order (invalid, read-only, unaddressable, then kind or type). Each
// refused call leaves the value unchanged; a recovered panic drops the
// owned arguments it was given. The equivalent Go program is at the end
// (go run prints this golden). GBC-only refusals: reflect_mutvalue_gbc.go.

import (
	"fmt"
	"reflect"
)

type T struct {
	N      int
	S      string
	L      []int
	B      []byte
	M      map[string]int
	A      any
	hidden int
}

func try(name string, f func()) {
	defer func() {
		fmt.Println(name+":", recover())
	}()
	f()
}

func main() {
	t := T{L: make([]int, 2, 3), A: 5}
	one := 1
	try("unexported", func() { reflect.MutValueOf(mut(t)).Elem().Field(6).SetInt(1) })
	try("unaddressable", func() { reflect.MutValueOf(mut(t)).SetInt(1) })
	try("interface elem", func() { reflect.MutValueOf(mut(t)).Elem().Field(5).Elem().SetInt(1) })
	try("kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).SetString("x") })
	try("uint kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).SetUint(1) })
	try("float kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(1).SetFloat(1) })
	try("bool kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(1).SetBool(true) })
	try("type", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).Set("x") })
	try("zero value", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).Set(nil) })
	try("invalid", func() { reflect.MutValueOf(mut(t)).Elem().FieldByName(&"Missing").SetInt(1) })
	try("setlen", func() { reflect.MutValueOf(mut(t)).Elem().Field(2).SetLen(4) })
	try("setcap", func() { reflect.MutValueOf(mut(t)).Elem().Field(2).SetCap(1) })
	try("setbytes", func() { reflect.MutValueOf(mut(t)).Elem().Field(2).SetBytes([]byte("x")) })
	try("nil map", func() { reflect.MutValueOf(mut(t)).Elem().Field(4).SetMapIndex("k", 1) })
	try("delete nil map", func() { reflect.MutValueOf(mut(t)).Elem().Field(4).SetMapIndex("k", nil) })
	try("map key", func() { reflect.MutValueOf(mut(t)).Elem().Field(4).SetMapIndex(1, 1) })
	try("map kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).SetMapIndex("k", 1) })
	try("elem", func() { reflect.MutValueOf(mut(t)).Elem().Elem() })
	try("field", func() { reflect.MutValueOf(mut(t)).Elem().Field(9) })
	try("index", func() { reflect.MutValueOf(mut(t)).Elem().Field(2).Index(5) })
	try("index kind", func() { reflect.MutValueOf(mut(t)).Elem().Field(0).Index(0) })
	try("makeslice", func() { reflect.MakeSlice(reflect.TypeOf(&one), 0, 0) })
	try("makeslice len", func() { reflect.MakeSlice(reflect.TypeOf(&t.L), 2, 1) })
	try("makemap", func() { reflect.MakeMap(reflect.TypeOf(&one)) })
	try("new nil", func() { reflect.New(reflect.Type{}) })
	try("ok", func() { reflect.MutValueOf(mut(t)).Elem().Field(2).SetLen(3) })
	fmt.Println(t.N, t.S, t.L, t.M == nil)
}

// The equivalent Go program (go run prints this golden):
//
//	package main
//
//	import (
//		"fmt"
//		"reflect"
//	)
//
//	type T struct {
//		N      int
//		S      string
//		L      []int
//		B      []byte
//		M      map[string]int
//		A      any
//		hidden int
//	}
//
//	func try(name string, f func()) {
//		defer func() {
//			fmt.Println(name+":", recover())
//		}()
//		f()
//	}
//
//	func main() {
//		t := T{L: make([]int, 2, 3), A: 5}
//		try("unexported", func() { reflect.ValueOf(&t).Elem().Field(6).SetInt(1) })
//		try("unaddressable", func() { reflect.ValueOf(&t).SetInt(1) })
//		try("interface elem", func() { reflect.ValueOf(&t).Elem().Field(5).Elem().SetInt(1) })
//		try("kind", func() { reflect.ValueOf(&t).Elem().Field(0).SetString("x") })
//		try("uint kind", func() { reflect.ValueOf(&t).Elem().Field(0).SetUint(1) })
//		try("float kind", func() { reflect.ValueOf(&t).Elem().Field(1).SetFloat(1) })
//		try("bool kind", func() { reflect.ValueOf(&t).Elem().Field(1).SetBool(true) })
//		try("type", func() { reflect.ValueOf(&t).Elem().Field(0).Set(reflect.ValueOf("x")) })
//		try("zero value", func() { reflect.ValueOf(&t).Elem().Field(0).Set(reflect.Value{}) })
//		try("invalid", func() { reflect.ValueOf(&t).Elem().FieldByName("Missing").SetInt(1) })
//		try("setlen", func() { reflect.ValueOf(&t).Elem().Field(2).SetLen(4) })
//		try("setcap", func() { reflect.ValueOf(&t).Elem().Field(2).SetCap(1) })
//		try("setbytes", func() { reflect.ValueOf(&t).Elem().Field(2).SetBytes([]byte("x")) })
//		try("nil map", func() { reflect.ValueOf(&t).Elem().Field(4).SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf(1)) })
//		try("delete nil map", func() { reflect.ValueOf(&t).Elem().Field(4).SetMapIndex(reflect.ValueOf("k"), reflect.Value{}) })
//		try("map key", func() { reflect.ValueOf(&t).Elem().Field(4).SetMapIndex(reflect.ValueOf(1), reflect.ValueOf(1)) })
//		try("map kind", func() { reflect.ValueOf(&t).Elem().Field(0).SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf(1)) })
//		try("elem", func() { reflect.ValueOf(&t).Elem().Elem() })
//		try("field", func() { reflect.ValueOf(&t).Elem().Field(9) })
//		try("index", func() { reflect.ValueOf(&t).Elem().Field(2).Index(5) })
//		try("index kind", func() { reflect.ValueOf(&t).Elem().Field(0).Index(0) })
//		try("makeslice", func() { reflect.MakeSlice(reflect.TypeOf(1), 0, 0) })
//		try("makeslice len", func() { reflect.MakeSlice(reflect.TypeOf(t.L), 2, 1) })
//		try("makemap", func() { reflect.MakeMap(reflect.TypeOf(1)) })
//		try("new nil", func() { reflect.New(nil) })
//		try("ok", func() { reflect.ValueOf(&t).Elem().Field(2).SetLen(3) })
//		fmt.Println(t.N, t.S, t.L, t.M == nil)
//	}
