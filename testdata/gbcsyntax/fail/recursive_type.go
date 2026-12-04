//go:build gbc

package main

type C struct { // ERROR type "invalid recursive type C"
	m, o C
}

type A struct { // ERROR type "invalid recursive type A"
	b B
}

type B struct {
	arr [2]A
}

type OK struct {
	next *OK // indirection through an owning box is fine
	kids []OK
}

func main() {
	a := C{}
	_ = a
	x := A{}
	_ = x
	o := OK{}
	_ = o
}
