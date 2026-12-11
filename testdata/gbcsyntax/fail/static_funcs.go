//go:build gbc

package main

// Static function values (docs/design/0081-image.md, "Amends 0013 and
// 0048"), the values the type checker rejects: a static value is made
// only from a named function or a function literal that captures
// nothing, so a stored static value reaches no data but package-level
// state. Closures with captures, owning and borrowing closure
// variables, parameters, call results and method values are refused,
// at a call (naming the parameter) and anywhere else.

import "fmt"

type entry struct {
	apply func(static, a, b int) int
}

type num struct{ n int }

func (x ref[num]) Add(a, b int) int { return x.n + a + b }

func register(name string, apply func(static, a, b int) int) {
	_ = entry{apply: apply}
	fmt.Println(name)
}

func add(a, b int) int { return a + b }

func makeAdder() *func(a, b int) int {
	return &func(a, b int) int { return a + b }
}

// a literal capturing a local, passed to a static parameter
func capturing() {
	limit := 10
	register("x", func(a, b int) int { return a + b + limit }) // ERROR send "cannot pass a closure that captures limit as static parameter apply: only named functions and function literals that capture nothing may be stored by register"
}

// an owning closure variable
func owningVar() {
	f := makeAdder()
	register("x", f) // ERROR send "cannot pass f (type *func(int, int) int) as static parameter apply: only named functions and function literals that capture nothing may be stored by register (its environment is not known here)"
}

// a borrowing closure variable, even one bound to a capture-free literal
func borrowingVar() {
	f := func(a, b int) int { return a * b }
	register("x", f) // ERROR send "cannot pass f (type func(int, int) int) as static parameter apply"
}

// a plain func parameter: any closure
func param(f func(a, b int) int) {
	register("x", f) // ERROR send "cannot pass f (type func(int, int) int) as static parameter apply"
}

// a method value holds its receiver
func methodValue() {
	n := num{1}
	register("x", n.Add) // ERROR send "cannot pass n.Add (type func(int, int) int) as static parameter apply"
}

// outside calls: a struct field, a variable, a conversion
func elsewhere() {
	k := 2
	_ = entry{apply: func(a, b int) int { return a * k }} // ERROR send "cannot use a closure that captures k as type func(static, int, int) int in struct literal"
	var s func(static, a, b int) int = func(a, b int) int { return a + k } // ERROR send "cannot use a closure that captures k as type func(static, int, int) int in"
	_ = s
	type op func(static, a, b int) int
	_ = op(func(a, b int) int { return a - k }) // ERROR send "cannot use a closure that captures k as type op in conversion"
	g := makeAdder()
	var t func(static, a, b int) int = g // ERROR send "cannot use g (type *func(int, int) int) as type func(static, int, int) int in"
	_ = t
}

// a static value does not come back from a borrowing func
func back(f func(a, b int) int) func(static, a, b int) int {
	return f // ERROR send "cannot use f (type func(int, int) int) as type func(static, int, int) int in return statement"
}

// a static function type cannot return a reference
type refRes func(static, s ref[string]) ref[string] // ERROR type "a static function type cannot return a reference"

func main() {
	register("add", add)
}
