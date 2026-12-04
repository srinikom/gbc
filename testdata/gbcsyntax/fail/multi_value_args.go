//go:build gbc

package main

// Multi-value call arguments f(g()) (M22, docs/design/0024-go-compat-gaps.md).

type R struct{ name string }

func (r mut[R]) Drop() {}

func pair() (int, string) { return 1, "a" }
func two() (int, int)     { return 1, 2 }
func rs() (R, R)          { return R{"a"}, R{"b"} }

func one(n int)            {}
func three(a, b, c int)    {}
func take(n int, s string) {}
func ints(a, b int)        {}
func sum(xs ...int) int    { return len(xs) }
func fix(a mut[R], b R)    {}

func main() {
	one(two())         // ERROR type "too many arguments in call to one (have 2, want 1)"
	three(two())       // ERROR type "not enough arguments in call to three (have 2, want 3)"
	ints(pair())       // ERROR type "cannot use pair(...) (type string) as type int in argument to ints"
	x := clone(pair()) // ERROR type "multiple-value pair(...) in single-value context"
	n := len(pair())   // ERROR type "multiple-value pair(...) in single-value context"
	take(pair(), "b")  // ERROR type "multiple-value pair(...) in single-value context"
	go sum(two())      // ERROR unsupported "go statement: sum is variadic"
	defer sum(two())   // ERROR unsupported "defer of a call to variadic sum is not supported"
	fix(rs())          // ERROR type "cannot use rs(...) (type R) as type mut[R] in argument to fix"
	_, _ = x, n
}
