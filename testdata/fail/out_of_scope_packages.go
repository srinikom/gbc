package main

// Packages GBC does not provide by design (M85,
// docs/design/0064-out-of-scope-packages.md): each import, blank ones
// included, is rejected with why and what to use instead.

import (
	"fmt"
	_ "net/http/pprof"   // ERROR unsupported "package \"net/http/pprof\" is not provided by GBC by design: it serves runtime/pprof's profiles, which GBC does not provide; profile the native executable with perf or another native profiler (docs/design/0064-out-of-scope-packages.md)"
	_ "plugin"           // ERROR unsupported "package \"plugin\" is not provided by GBC by design: it loads Go code built with -buildmode=plugin at run time, and GBC compiles the whole program ahead of time; link the code into the program (docs/design/0064-out-of-scope-packages.md)"
	_ "runtime/cgo"      // ERROR unsupported "package \"runtime/cgo\" is not provided by GBC by design: GBC programs do not call C through cgo (they link only libc and pthreads); there is no cgo: C is reached only through the standard library's externs (docs/design/0064-out-of-scope-packages.md)"
	_ "runtime/coverage" // ERROR unsupported "package \"runtime/coverage\" is not provided by GBC by design: its counters are written by Go's toolchain (go build -cover), which GBC does not use; measure coverage of the Go source with go test -cover (docs/design/0064-out-of-scope-packages.md)"
	_ "runtime/pprof"    // ERROR unsupported "package \"runtime/pprof\" is not provided by GBC by design: it samples Go's runtime (goroutine stacks, the garbage-collected heap); profile the native executable with perf or another native profiler (docs/design/0064-out-of-scope-packages.md)"
	_ "runtime/race"     // ERROR unsupported "package \"runtime/race\" is not provided by GBC by design: Go's race detector instruments Go's runtime, and GBC's ownership rules reject data races in safe code; build with gbc build -tsan to run the program under ThreadSanitizer (docs/design/0064-out-of-scope-packages.md)"
	_ "runtime/trace"    // ERROR unsupported "package \"runtime/trace\" is not provided by GBC by design: it records the events of Go's runtime and scheduler; trace the native executable with perf or another native tracer (docs/design/0064-out-of-scope-packages.md)"
	_ "testing/synctest" // ERROR unsupported "package \"testing/synctest\" is not provided by GBC by design: it needs Go's runtime support for goroutine bubbles and a fake clock, and GBC's scheduler has neither; test with real time, channels and sync.WaitGroup (docs/design/0064-out-of-scope-packages.md)"
	"unique"             // ERROR unsupported "package \"unique\" is not provided by GBC by design: unique.Make interns values in a table that Go's garbage collector prunes, and GBC has no tracing GC; compare the values themselves, or intern them in a map the program owns (docs/design/0064-out-of-scope-packages.md)"
	_ "weak"             // ERROR unsupported "package \"weak\" is not provided by GBC by design: weak.Pointer observes Go's garbage collector, and GBC has no tracing GC; mark back pointers //gbc:weak (a weak reference to an rc-shared value, docs/directives.md) (docs/design/0064-out-of-scope-packages.md)"
)

func main() {
	// uses of a rejected package report nothing more
	h := unique.Make("x")
	fmt.Println(h.Value() == "x")
}
