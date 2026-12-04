package main

// Package-level variables cannot be moved out of, in this package or
// another (docs/design/0013-packages.md). In Go input a write to a
// package-level variable is lowered (an atomic, or rejected by the
// translator), so the read-only rules are tested in GBC syntax:
// gbcsyntax/pkgs/fail/globalborrow (split in M53 T6).

import (
	"fmt"

	"example.com/globalborrow/lib"
)

var Name = "gbc"

func steal() string {
	//gbc:move
	return Name // ERROR move "cannot move out of package-level variable Name (borrow it with &Name, or copy it with clone(Name))"
}

func main() {
	//gbc:move
	b := lib.Boxed // ERROR move "cannot move out of package-level variable lib.Boxed"
	fmt.Println(Name, b.N, steal()) // reading Name: fine
}
