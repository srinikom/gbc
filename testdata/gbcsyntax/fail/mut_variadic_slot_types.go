//go:build gbc

package main

// An any variable lent itself through a ...mut[any] or mut[any]
// argument (docs/design/0076-database-sql.md decision 1 (A), "lend the
// slot"): only a case *any binding of a type switch over a mut[any]
// borrows the variable, so only through it can the callee store a new
// value; what it stores is an owned value (never a borrow of its own
// locals or of another destination), and the binding is a borrow like
// any other (never returned or kept in a global). The borrow checker's
// rejections are in mut_variadic_slot.go.

import "fmt"

type Ref[a lifetime] struct{ p ref[int, a] }

func storeStruct(dest ...mut[any]) {
	x := 5
	switch d := dest[0].(type) {
	case *any:
		*d = Ref{p: &x} // ERROR type "cannot use Ref{...} (type Ref) as any value in assignment: an interface value owns its value, and Ref holds borrowed references"
	}
}

func storeElem(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		*d = dest[1] // ERROR type "cannot use dest[1] (type mut[any]) as any value in assignment: an owned interface value cannot be made from a reference"
	}
}

func storeClosure(dest ...mut[any]) {
	x := 5
	switch d := dest[0].(type) {
	case *any:
		*d = func() { fmt.Println(x) } // ERROR type "cannot use func literal"
	}
}

// a mut[any] that is not a case *any binding lends a value, which
// cannot be replaced
func notSlot(v mut[any]) {
	*v = 3 // ERROR type "cannot dereference interface reference v: it designates the dynamic value; call its methods or use a type assertion"
}

func reassign(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		e := d
		e = dest[1] // ERROR type "cannot use dest[1] (type mut[any]) as a borrow of an any variable in assignment: only a case *any binding of a type switch over a mut[any] borrows the variable itself"
		*e = 1
	}
}

// a shared borrow lends no variable
func refCase(v ref[any]) {
	switch v.(type) {
	case *any: // ERROR unsupported "pointer to interface type any is not supported: an interface value already owns its dynamic value"
	}
}

func assertSlot(v mut[any]) {
	_ = v.(*any) // ERROR unsupported "pointer to interface type any is not supported"
}

type Empty interface{}

func namedCase(v mut[any]) {
	switch v.(type) {
	case *Empty: // ERROR unsupported "pointer to interface type Empty is not supported"
	}
}

func escape(dest ...mut[any]) mut[any] { // ERROR lifetime "a function with a ...mut[any] parameter cannot return a reference (mut[any]): the destinations are lent for the call only"
	return dest[0]
}

var gd mut[any] // ERROR lifetime "package-level variable gd cannot hold a borrow (type mut[any]): globals cannot borrow other values"

func main() {
	var v any
	storeStruct(mut(v))
	fmt.Println(v)
}
