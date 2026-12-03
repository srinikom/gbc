// Package util (example.com/samename/y/util): the same package name and
// function names as x/util, with closures of other layouts.
package util

import "sync"

// Name is used as a func value by main.
func Name() string { return "y" }

// Run calls a closure capturing three strings.
func Run() string {
	a, b, c := "left-", "middle-", "right"
	f := func() string { return a + b + c }
	return f()
}

// Spawn runs a closure capturing two strings on a goroutine.
func Spawn() string {
	a, b := "go", "routine"
	out := ""
	var wg sync.WaitGroup
	wg.Go(func() { out = a + b })
	wg.Wait()
	return out
}

// Counter returns a closure that owns two ints.
func Counter() func() int {
	step, n := 10, 0
	return func() int {
		n += step
		return n
	}
}

// T is a type of the same name in both util packages.
type T struct{ A, B, C string }
