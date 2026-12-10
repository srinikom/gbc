package main

// flag.Usage and FlagSet.Usage hold only plain code pointers (docs/
// design/0072-translator-corpus-gaps-4.md decision 7a, the human's
// 2026-12-06 rule for function values in globals): a function literal
// with captures is rejected, and so is a copy of the hook.

import (
	"flag"
	"fmt"
)

func main() {
	name := "prog"
	flag.Usage = func() { fmt.Println("usage of", name) } // ERROR translate "flag.Usage can hold only a named function or a function literal that captures nothing"
	u := flag.Usage // ERROR translate "flag.Usage is an owning closure behind its own lock"
	u()
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	fs.Usage = func() { fmt.Println(name) } // ERROR translate "fs.Usage can hold only a named function or a function literal that captures nothing"
	flag.Parse()
}
