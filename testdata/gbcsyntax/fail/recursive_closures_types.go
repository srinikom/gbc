//go:build gbc

package main

// Recursive closures (0032 decision 3): only the var-then-assign-once
// form, with direct self-calls in the literal's own body.

import "fmt"

func other() int { return 0 }

func twice() {
	var f func() int
	f = func() int { return f() + 1 }
	f = other // ERROR type "f is assigned again: a recursive closure must be assigned once"
	fmt.Println(f())
}

func asValue() {
	var f func(n int) int
	f = func(n int) int {
		g := f // ERROR unsupported "a recursive closure can only call itself directly in its body"
		return g(n)
	}
	fmt.Println(f(1))
}

func nested() {
	var f func(n int) int
	f = func(n int) int {
		h := func() int { return f(n - 1) } // ERROR unsupported "a recursive closure can only call itself directly in its body"
		return h()
	}
	fmt.Println(f(1))
}

func goSelf() {
	var f func(n int)
	f = func(n int) {
		go f(n - 1) // ERROR unsupported "go statement calling a recursive closure from its own body is not supported"
	}
	f(1)
}

func deferSelf() {
	var f func(n int)
	f = func(n int) {
		if n > 0 {
			defer f(n - 1) // ERROR unsupported "defer of f is not supported"
		}
	}
	f(1)
}

func refResult() {
	x := 1
	var f func(n int) ref[int]
	f = func(n int) ref[int] {
		if n == 0 {
			return &x
		}
		return f(n - 1) // ERROR unsupported "a recursive closure returning a reference cannot call itself"
	}
	fmt.Println(*f(2))
}

// := does not bring f into scope inside the literal (as in Go)
func shortDecl() {
	g := func(n int) int {
		return g(n - 1) // ERROR type "undefined: g"
	}
	fmt.Println(g(1))
}

func main() {}
