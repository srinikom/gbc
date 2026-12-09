//go:build gbc

package main

import (
	"fmt"
	"maps"
)

// The rest of package maps (docs/design/0071-maps-rest.md): Clone, Copy
// and insertRef copy values, so the value type must be cloneable; Clone
// takes a map.

type Res struct{ ID int }

func (r mut[Res]) Drop() { fmt.Println("drop", r.ID) }

func main() {
	rs := map[string]Res{"a": {1}}
	c := maps.Clone(&rs) // ERROR type "cannot clone value of type map[string]Res"
	_ = c
	locks := map[string]mutex[int]{}
	l := maps.Clone(locks) // ERROR type "cannot clone value of type map[string]mutex[int]"
	_ = l
	d := map[string]Res{}
	maps.Copy(mut(d), &rs) // ERROR type "Res does not satisfy interface{ cloneable } (type argument for V of Copy): Res is not cloneable: Res has a Drop method"
	maps.Insert(mut(d), maps.All(&rs)) // ERROR type "Res does not satisfy interface{ cloneable } (type argument for V of insertRef): Res is not cloneable: Res has a Drop method"
	xs := []int{1}
	ys := maps.Clone(xs) // ERROR type "cannot use xs (type []int) as a map in argument to maps.Clone"
	_ = ys
	m := map[string]int{"a": 1}
	maps.DeleteFunc(mut(m), func(k string, v ref[int]) bool { return *v > 0 }) // ERROR type "as type func(string, int) bool in argument to maps.DeleteFunc"
}

// The library may clone a type parameter constrained by cloneable (0071
// decisions 2-3); user generic code may not yet (0039, unresolved).
func dup[T interface{ cloneable }](x ref[T]) T {
	return clone(*x) // ERROR type "cannot clone value of type T"
}
