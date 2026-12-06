package main

// Members of package runtime/debug GBC does not provide by design (M84,
// docs/design/0068-os-runtime-extras.md decision 5, the table of
// docs/design/0064-out-of-scope-packages.md decision 3): they promise
// Go's heap dumps, crash reports and recoverable memory faults.

import (
	"fmt"
	"os"
	"runtime/debug"
)

func main() {
	debug.WriteHeapDump(os.Stdout.Fd())                          // ERROR unsupported "debug.WriteHeapDump is not provided by GBC by design: it writes the heap of Go's garbage collector in a format Go's tools read; inspect the native executable with a debugger or heap profiler (docs/design/0064-out-of-scope-packages.md)"
	old := debug.SetPanicOnFault(true)                           // ERROR unsupported "debug.SetPanicOnFault is not provided by GBC by design: it turns memory faults into recoverable panics, and GBC's safe code has none to recover; delete the call (docs/design/0064-out-of-scope-packages.md)"
	err := debug.SetCrashOutput(os.Stderr, debug.CrashOptions{}) // ERROR unsupported "debug.CrashOptions is not provided by GBC by design: it configures SetCrashOutput, which GBC does not provide; redirect the program's standard error (docs/design/0064-out-of-scope-packages.md)" // ERROR unsupported "debug.SetCrashOutput is not provided by GBC by design: it sends Go's crash reports with every goroutine's stack, and a GBC program prints only the panic value; redirect the program's standard error (docs/design/0064-out-of-scope-packages.md)"
	fmt.Println(old, err)
}
