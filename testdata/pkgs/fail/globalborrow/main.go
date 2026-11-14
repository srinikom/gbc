package main

// Package-level variables are read-only after initialization, in every
// function including init (docs/design/0013-packages.md).

import (
	"fmt"

	"example.com/globalborrow/lib"
)

var Total int
var Name = "gbc"

func init() {
	Total = 1 // ERROR mutability "cannot assign to Total: package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T]"
}

func steal() string {
	return Name // ERROR move "cannot move out of package-level variable Name (borrow it with &Name, or copy it with clone(Name))"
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
	b := lib.Boxed                     // ERROR move "cannot move out of package-level variable lib.Boxed"
	ok := &Name                        // fine: a 'static shared borrow
	fmt.Println(*p, t, *ok, b.N, steal())
}
