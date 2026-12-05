//go:build gbc

package main

// reflect.Value[a] (docs/design/0038-type-descriptors.md, amendment A2;
// M42 T3): a shared borrow with the target's lifetime. Interface returns
// a borrowed any, so an owned value cannot be moved out of it; a Value
// cannot outlive its target. No setters: reflect_value_types.go.

import (
	"fmt"
	"reflect"
)

type T struct {
	Name string
	Tags []string
}

func moveOut() {
	t := T{Name: "bob"}
	v := reflect.ValueOf(&t)
	var s string = *v.Field(0).Interface().(string) // ERROR move "cannot move out of"
	fmt.Println(s)
}

func outlive() {
	var v reflect.Value
	{
		x := 1
		v = reflect.ValueOf(&x) // ERROR lifetime "x does not live long enough"
	}
	fmt.Println(v.Int())
}

func dropWhileBorrowed() {
	t := T{Tags: []string{"a"}}
	e := reflect.ValueOf(&t).Field(1)
	t = T{} // ERROR borrow "because it is borrowed"
	fmt.Println(e.Len())
}

func main() {
	moveOut()
	outlive()
	dropWhileBorrowed()
}
