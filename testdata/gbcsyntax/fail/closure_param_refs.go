//go:build gbc

package main

// Results of closure parameters: still exclusive, still checked.

func callm(f func() mut[int]) mut[int] { return f() }

func twiceCaller() {
	x := 1
	inc := func() mut[int] { return mut(x) }
	r1 := callm(inc)
	r2 := callm(inc) // ERROR borrow "cannot borrow inc as mutable more than once at a time"
	*r1 = 1
	*r2 = 2
}

func twiceCallee(f func() mut[int]) {
	r1 := f()
	r2 := f() // ERROR borrow "cannot borrow f as mutable more than once at a time"
	*r1 = 1
	*r2 = 2
}

// an owning closure's environment is owned by this function
func owned(f *func() ref[int]) ref[int] { return f() } // ERROR lifetime "cannot return a reference to f: parameter f is owned by this function"

func annotated[a lifetime](f func() ref[int], p ref[int, a]) ref[int, a] { return f() } // ERROR lifetime "cannot return a value borrowing from parameter f: the result type only allows lifetime a"

func main() {}
