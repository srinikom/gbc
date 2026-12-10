//go:build gbc

package main

// flag.Usage is a function behind its own lock (docs/design/0072-
// translator-corpus-gaps-4.md decision 7a): outside package flag it is
// only assigned a named function or a capture-free literal, called or
// compared with nil, so it only ever holds plain code pointers.

import (
	"flag"
	"fmt"
)

func usage() { fmt.Println("usage") }

func main() {
	*flag.Usage.Lock() = usage
	*flag.Usage.Lock() = &func() { fmt.Println("lit") }
	(*flag.Usage.Lock())()
	if *flag.Usage.Lock() != nil {
		fmt.Println("set")
	}
	n := 1
	*flag.Usage.Lock() = &func() { fmt.Println(n) } // ERROR unsupported "the value assigned is not a plain code pointer"
	g := flag.Usage.Lock() // ERROR unsupported "flag.Usage is a function value behind its own lock"
	(*g)()
	f := take(*flag.Usage.Lock()) // ERROR unsupported "this use is not one of its forms"
	f()
}
