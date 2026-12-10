//go:build gbc

package main

// An any variable lent itself through a ...mut[any] argument
// (docs/design/0076-database-sql.md decision 1 (A), "lend the slot"):
// the variable is exclusively borrowed for the call, so the caller
// cannot lend it twice, read it, keep a closure over it or move it while
// it is lent; in the callee the case *any binding d is an ordinary
// exclusive borrow: *d cannot be moved out, replaced while a borrow of
// its old value is live, or lent twice. The type checker's rejections
// are in mut_variadic_slot_types.go.

import "fmt"

func moveOut(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		x := *d // ERROR move "cannot move out of *d, which is behind a reference"
		fmt.Println(x)
	}
}

// replacing the old value while a borrow of it is used: the borrow
// would read a dropped value
func holdOld(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		switch s := (*d).(type) {
		case string:
			*d = 1 // ERROR borrow "cannot borrow *d as mutable because it is also borrowed as shared"
			fmt.Println(*s)
		}
	}
}

func twice(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		set(dest[0]) // ERROR borrow "cannot borrow *dest[_] as mutable more than once at a time"
		*d = 2
	}
}

func lendTwice(dest ...mut[any]) {
	switch d := dest[0].(type) {
	case *any:
		scan(mut(*d), d) // ERROR borrow "cannot move out of d because it is borrowed"
	}
}

func set(v mut[any]) {}

func scan(dest ...mut[any])                {}
func scanOwned(v any, dest ...mut[any])    {}
func scanRef(v ref[any], dest ...mut[any]) {}
func scanF(f func(), dest ...mut[any])     {}

func main() {
	var v any
	scan(mut(v), mut(v)) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	scanRef(&v, mut(v))  // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
	f := func() { fmt.Println(v) }
	scanF(f, mut(v))     // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
	scanOwned(v, mut(v)) // ERROR borrow "cannot move out of v because it is borrowed"
	var w any = "x"
	scan(mut(w))      // ok
	fmt.Println(v, w) // ERROR move "use of moved value: v"
}
