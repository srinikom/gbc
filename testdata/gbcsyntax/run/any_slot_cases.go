//go:build gbc

package main

// Type switches and assertions over a mut[any] that may be a lent any
// variable (docs/design/0076-database-sql.md decision 1 (A); maintenance
// 2026-12-10): mut(v) of an any variable lends the variable itself. A
// switch with a case *any matches the variable only there (Go's *any is
// no other pointer type); a switch without one, and an assertion, see
// the variable's value, an exclusive borrow of it: writes through the
// binding reach the caller's value. The equivalent Go program is at the
// end; its go run output is the golden.

import "fmt"

type C struct{ N int }

// bump has no case *any: it sees the value a lent variable holds.
func bump(x mut[any]) {
	switch v := x.(type) {
	case C:
		v.N += 100
	default:
		fmt.Println("bump: other")
	}
}

// fill has a case *any: a lent variable is replaced there, whatever it
// holds; a value lent directly is still matched by case C.
func fill(x mut[any]) {
	switch v := x.(type) {
	case C:
		v.N = -1
	case *any:
		*v = "filled"
	}
}

// set asserts: it sees the value a lent variable holds.
func set(x mut[any]) {
	c := x.(C)
	c.N = 42
}

func main() {
	var a any = &C{7}
	bump(mut(a))
	var s any = "str"
	bump(mut(s))
	fmt.Println(a)

	set(mut(a))
	fmt.Println(a)

	c := C{3}
	fill(mut(c))
	fmt.Println(c)
	fill(mut(a))
	fmt.Println(a)
}

// The equivalent Go program (a lent any variable is the pointer it holds
// for bump and set, and fill's case *any is &a):
//
//	package main
//
//	import "fmt"
//
//	type C struct{ N int }
//
//	func bump(x any) {
//		switch v := x.(type) {
//		case *C:
//			v.N += 100
//		default:
//			fmt.Println("bump: other")
//		}
//	}
//
//	func fill(x any) {
//		switch v := x.(type) {
//		case *C:
//			v.N = -1
//		case *any:
//			*v = "filled"
//		}
//	}
//
//	func set(x any) {
//		c := x.(*C)
//		c.N = 42
//	}
//
//	func main() {
//		var a any = &C{7}
//		bump(a)
//		var s any = "str"
//		bump(s)
//		fmt.Println(a)
//
//		set(a)
//		fmt.Println(a)
//
//		c := C{3}
//		fill(&c)
//		fmt.Println(c)
//		fill(&a)
//		fmt.Println(a)
//	}
