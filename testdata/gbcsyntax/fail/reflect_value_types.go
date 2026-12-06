//go:build gbc

package main

// reflect.Value is read-only (docs/design/0038-type-descriptors.md,
// amendment A2, A4; M42 T3): no setters (they are MutValue's, 0057).
// A Type compares with == since M89 (a struct of numbers, 0063
// decision 6), as with Equal.

import "reflect"

type T struct{ Name string }

func main() {
	t := T{}
	v := reflect.ValueOf(&t)
	v.Field(0).SetString(&"x")         // ERROR type "has no field or method SetString"
	_ = v.Type() == reflect.TypeOf(&t)
	_ = reflect.DeepEqual(1, 2)        // ERROR unsupported "reflect.DeepEqual is not provided"
}
