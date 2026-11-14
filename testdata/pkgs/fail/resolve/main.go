package main

// Import resolution errors (docs/design/0013-packages.md).

import (
	"fmt"

	"example.com/resolve/empty"   // ERROR unsupported "cannot find package \"example.com/resolve/empty\" (no Go files in"
	"example.com/resolve/missing" // ERROR unsupported "cannot find package \"example.com/resolve/missing\" (no directory"
	"example.com/resolve/mixed"
	"example.com/resolve/prog"
	"github.com/some/dep"         // ERROR unsupported "cannot find package \"github.com/some/dep\": it is neither in module example.com/resolve nor a GBC standard-library package"
	"gbc/prelude"                 // ERROR unsupported "cannot find package \"gbc/prelude\""
)

func main() { fmt.Println(mixed.A()) }
