//go:build gbc

package main

// Package-level variables are read-only after initialization, in every
// function including init (docs/design/0013-packages.md). In Go input
// the translator lowers writes to package-level variables (an atomic) or
// rejects them itself, so these rules are tested in GBC syntax; the moves
// out of package-level variables are in Go: pkgs/fail/globalborrow
// (split in M53 T6).

import (
	"fmt"

	"example.com/globalborrow/lib"
)

var Total int
var Name = "gbc"

func init() {
	Total = 1 // ERROR mutability "cannot assign to Total: package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T]"
}

func main() {
	Total++                            // ERROR mutability "cannot assign to Total"
	lib.Hits.Inc()                     // ERROR mutability "cannot borrow lib.Hits as mutable"
	p := mut(Total)                    // ERROR mutability "cannot borrow Total as mutable"
	t := take(Name)                    // ERROR mutability "cannot take Name"
	lib.Names = append(lib.Names, "b") // ERROR mutability "cannot assign to lib.Names"
	lib.Index["k"] = 1                 // ERROR mutability "map lib.Index"
	lib.Names[0] = "z"                 // ERROR mutability "cannot assign to lib.Names[_] (part of package-level variable lib.Names)"
	lib.Boxed.N = 2                    // ERROR mutability "cannot assign to lib.Boxed.N (part of package-level variable lib.Boxed)"
	ok := &Name                        // fine: a 'static shared borrow
	fmt.Println(*p, t, *ok)
}
