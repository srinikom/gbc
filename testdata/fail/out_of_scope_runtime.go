package main

// Members of package runtime GBC does not provide by design (M85,
// docs/design/0064-out-of-scope-packages.md decision 3): they exist to
// talk to Go's garbage collector.

import (
	"fmt"
	"runtime"
)

type file struct{ name string }

func main() {
	f := &file{name: "a"}
	runtime.SetFinalizer(f, func(f *file) { fmt.Println("finalized", f.name) }) // ERROR unsupported "runtime.SetFinalizer is not provided by GBC by design: GBC frees a value when its owner goes away, with no garbage collector to run finalizers; put the cleanup in a method (Close) and defer it (docs/design/0064-out-of-scope-packages.md)"
	runtime.AddCleanup(f, func(n string) { fmt.Println("cleaned", n) }, f.name) // ERROR unsupported "runtime.AddCleanup is not provided by GBC by design: GBC frees a value when its owner goes away, with no garbage collector to run cleanups; put the cleanup in a method (Close) and defer it (docs/design/0064-out-of-scope-packages.md)"
	fmt.Println(f.name)
	runtime.KeepAlive(f) // ERROR unsupported "runtime.KeepAlive is not provided by GBC by design: a value lives until its owner's scope ends, so there is nothing to keep alive; delete the call (docs/design/0064-out-of-scope-packages.md)"
}
