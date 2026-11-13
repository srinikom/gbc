package main

// Type errors for closures and function values.

type H struct {
	cb func() // ERROR unsupported "cannot be stored in a struct field"
}

type R struct{ N int }

func (r ref[R]) Get() int { return r.N }

func refResult(x ref[int]) ref[int] { return x }

func noop() {}

func main() {
	x := 1
	r := &x
	g := &func() { println(*r) } // ERROR lifetime "owning closure cannot capture r (type ref[int])"
	var fs []func()              // ERROR unsupported "cannot be stored in a slice or array"
	var f func(int) ref[int]     // ERROR unsupported "function values cannot return references"
	h := func() ref[int] {       // ERROR unsupported "function literals cannot return references"
		return r
	}
	k := refResult                      // ERROR unsupported "function refResult returns a reference"
	var n func()                        // ok: declared, assigned later
	var m func(int) = func(s string) {} // ERROR type "cannot use func literal (type func(string)) as type func(int)"
	var o *func() = func() {}           // ERROR type "write &func(...) {...} for an owning closure"
	y := 5
	y() // ERROR type "cannot call non-function y"
	rv := R{N: 1}
	mv := R.Get     // ERROR unsupported "method expression"
	println(o == o) // ERROR type "invalid operation"
	noop()()        // ERROR type "noop(...) (no value) used as function"
	_, _, _, _, _, _, _, _ = fs, h, k, n, m, o, mv, rv
}
