//go:build gbc

package main

// Variadic declarations and calls (M17, docs/design/0019-variadics.md).

import "fmt"

func bad2(xs ...ref[int]) {} // ERROR unsupported "cannot be stored in a variadic parameter"

func sum(xs ...int) int { return len(xs) }

func names(prefix ref[string], xs ...string) int { return len(xs) }

type Shape interface{ Area() float64 }

type Sq struct{ S float64 }

func (s ref[Sq]) Area() float64 { return s.S * s.S }

func shapes(ss ...Shape) int { return len(ss) }

func main() {
	sum(1, "a") // ERROR type "cannot use \"a\" (untyped string) as int value"
	names()     // ERROR type "not enough arguments in call to names (have 0, want at least 1)"
	strs := []string{"a"}
	sum(strs...)                 // ERROR type "cannot use strs (type []string) as []int value in argument to sum"
	names(&"p", "a", strs...)    // ERROR type "too many arguments in call to names (have 3, want 2)"
	shapes(Sq{1})                // ok: boxed implicitly, a value (0043 decision 2)
	shapes(&Sq{1}, &Sq{2})       // ok: the boxes move into the call's array
	go sum(1, 2)                 // ERROR unsupported "go statement: sum is variadic"
	defer sum(1)                 // ERROR unsupported "defer of a call to variadic sum is not supported"
	var f func(...int) int = sum // ok: function values keep the ... signature
	var g func([]int) int = sum  // ERROR type "cannot use sum"
	ns := []any{1}
	fmt.Println("x", ns...) // ERROR type "can only use ... with the only operand of fmt.Println (after the format)"
	_, _ = f, g
}
