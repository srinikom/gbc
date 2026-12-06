//go:build gbc

package main

// Packages out of scope by design (M85, 0064) in GBC syntax: the
// loader's diagnostic, as for Go input; unsafe and cgo keep their own.

import (
	"C"      // ERROR unsupported "cgo is not supported"
	"fmt"
	"unsafe" // ERROR unsupported "package unsafe is not supported: GBC has no unchecked pointer operations in safe code"
	"weak"   // ERROR unsupported "package \"weak\" is not provided by GBC by design: weak.Pointer observes Go's garbage collector, and GBC has no tracing GC; mark back pointers //gbc:weak (a weak reference to an rc-shared value, docs/directives.md) (docs/design/0064-out-of-scope-packages.md)"
)

func main() {
	fmt.Println(weak.Make(nil)) // uses of a rejected package report nothing more
}
