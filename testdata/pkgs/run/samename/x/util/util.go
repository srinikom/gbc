// Package util (example.com/samename/x/util) shares its package name and
// function names with example.com/samename/y/util; their closures capture
// different variables.
package util

import "sync"

// Name is used as a func value by main.
func Name() string { return "x" }

// Run calls a closure capturing one int.
func Run() int {
	n := 5
	f := func() int { return n * 2 }
	return f()
}

// Spawn runs a closure capturing one int on a goroutine.
func Spawn() int {
	n := 21
	out := 0
	var wg sync.WaitGroup
	wg.Go(func() { out = n * 2 })
	wg.Wait()
	return out
}

// Counter returns a closure that owns one int.
func Counter() func() int {
	n := 0
	return func() int {
		n++
		return n
	}
}

// T is a type of the same name in both util packages.
type T struct{ N int }
