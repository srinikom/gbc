//go:build gbc

package main

// reflect.Value is read-only (docs/design/0038-type-descriptors.md,
// amendment A2, A4; M42 T3): no setters (they are MutValue's, 0057), and
// a Type is compared with Equal (GBC structs have no ==).

import "reflect"

type T struct{ Name string }

func main() {
	t := T{}
	v := reflect.ValueOf(&t)
	v.Field(0).SetString(&"x")         // ERROR type "has no field or method SetString"
	_ = v.Type() == reflect.TypeOf(&t) // ERROR type "operator == not defined"
	_ = reflect.DeepEqual(1, 2)        // ERROR unsupported "reflect.DeepEqual is not provided"
}
