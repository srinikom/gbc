//go:build gbc

package main

// reflect.MutValue (docs/design/0057-reflect-mutvalue.md decisions 1 and
// 8; M64 T1): made only from a mutable borrow, never from a Value, and,
// as a borrowing struct, never stored in a slice, map or owned value.

import (
	"fmt"
	"reflect"
)

func fromSharedBorrow() {
	x := 1
	v := reflect.MutValueOf(&x) // ERROR mutability "cannot use shared reference &x"
	v.Elem().SetInt(2)
}

func valueIsReadOnly() {
	x := 1
	v := reflect.ValueOf(&x)
	v.SetInt(2) // ERROR type "has no field or method SetInt"
}

func inSlice() {
	x := 1
	vs := []reflect.MutValue{reflect.MutValueOf(mut(x))} // ERROR unsupported "cannot be stored in a slice or array"
	fmt.Println(len(vs))
}

func main() {
	fromSharedBorrow()
	valueIsReadOnly()
	inSlice()
}
