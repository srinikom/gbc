//go:build gbc

package main

// Type errors for slice views.

type Holder struct {
	v view[int] // ERROR unsupported "cannot be stored in a struct field"
}

type F struct{ Name string }

func (f mut[F]) Drop() {}

func main() {
	s := []int{1, 2, 3}
	v := s[:]
	v = append(v, 1)          // ERROR type "cannot append to a view"
	_ = cap(v)                // ERROR type "views have no capacity"
	_ = s[0:1:2]              // ERROR unsupported "3-index slices are not supported"
	copy(v, s)                // ERROR mutability "cannot copy into shared view v"
	var vs []view[int]        // ERROR unsupported "cannot be stored in a slice or array"
	var m mutview[int] = s[:] // ERROR mutability "cannot use shared view s[:] as mutview[int]"
	x := 5
	_ = x[1:] // ERROR type "cannot slice x"
	fs := []F{{"a"}}
	_ = clone(fs[:]) // ERROR type "cannot clone value of type []F"
	ss := []string{"a"}
	copy(ss, s) // ERROR type "arguments to copy have different element types"
	_ = view(s) // ERROR type "view[T] is a type"
	arr := [2]int{1, 2}
	copy(arr, s) // ERROR type "copy destination arr is an array"
	_ = vs
	_ = m
}
