// Package stdscope lists the parts of Go's standard library GBC will not
// provide by design (docs/design/0064-out-of-scope-packages.md): the
// loader rejects imports of the packages, the checker rejects the
// members, and scripts/stdcov reports them apart from what is merely
// missing.
package stdscope

import "fmt"

// Doc is the design document every diagnostic cites.
const Doc = "docs/design/0064-out-of-scope-packages.md"

// Entry is one package or member out of scope by design.
type Entry struct {
	Path string // import path; for a member, its package's path
	Name string // member name; "" for a whole package
	Why  string // why GBC does not provide it
	Alt  string // what to use instead
}

// Packages are the rejected packages, sorted by path.
var Packages = []Entry{
	{Path: "net/http/pprof", Why: "it serves runtime/pprof's profiles, which GBC does not provide", Alt: "profile the native executable with perf or another native profiler"},
	{Path: "plugin", Why: "it loads Go code built with -buildmode=plugin at run time, and GBC compiles the whole program ahead of time", Alt: "link the code into the program"},
	{Path: "runtime/cgo", Why: "GBC programs do not call C through cgo (they link only libc and pthreads)", Alt: "there is no cgo: C is reached only through the standard library's externs"},
	{Path: "runtime/coverage", Why: "its counters are written by Go's toolchain (go build -cover), which GBC does not use", Alt: "measure coverage of the Go source with go test -cover"},
	{Path: "runtime/pprof", Why: "it samples Go's runtime (goroutine stacks, the garbage-collected heap)", Alt: "profile the native executable with perf or another native profiler"},
	{Path: "runtime/race", Why: "Go's race detector instruments Go's runtime, and GBC's ownership rules reject data races in safe code", Alt: "build with gbc build -tsan to run the program under ThreadSanitizer"},
	{Path: "runtime/trace", Why: "it records the events of Go's runtime and scheduler", Alt: "trace the native executable with perf or another native tracer"},
	{Path: "testing/synctest", Why: "it needs Go's runtime support for goroutine bubbles and a fake clock, and GBC's scheduler has neither", Alt: "test with real time, channels and sync.WaitGroup"},
	{Path: "unique", Why: "unique.Make interns values in a table that Go's garbage collector prunes, and GBC has no tracing GC", Alt: "compare the values themselves, or intern them in a map the program owns"},
	{Path: "weak", Why: "weak.Pointer observes Go's garbage collector, and GBC has no tracing GC", Alt: "mark back pointers //gbc:weak (a weak reference to an rc-shared value, docs/directives.md)"},
}

// Compiler lists packages the compiler rejects with its own diagnostic
// (internal/types); they are out of scope too, for the coverage report.
var Compiler = []Entry{
	{Path: "unsafe", Why: "GBC has no unchecked pointer operations in safe code", Alt: "use the standard library's safe APIs"},
}

// Members are rejected members of packages GBC provides, sorted.
var Members = []Entry{
	{Path: "runtime", Name: "AddCleanup", Why: "GBC frees a value when its owner goes away, with no garbage collector to run cleanups", Alt: "put the cleanup in a method (Close) and defer it"},
	{Path: "runtime", Name: "KeepAlive", Why: "a value lives until its owner's scope ends, so there is nothing to keep alive", Alt: "delete the call"},
	{Path: "runtime", Name: "SetFinalizer", Why: "GBC frees a value when its owner goes away, with no garbage collector to run finalizers", Alt: "put the cleanup in a method (Close) and defer it"},
}

// Package returns the diagnostic for an import of path, or "" if path is
// not rejected by design.
func Package(path string) string {
	for _, e := range Packages {
		if e.Path == path {
			return fmt.Sprintf("package %q is not provided by GBC by design: %s; %s (%s)", path, e.Why, e.Alt, Doc)
		}
	}
	return ""
}

// Member returns the diagnostic for a use of pkg.name (pkg as written,
// path the package's import path), or "" if it is not rejected by design.
func Member(path, pkg, name string) string {
	for _, e := range Members {
		if e.Path == path && e.Name == name {
			return fmt.Sprintf("%s.%s is not provided by GBC by design: %s; %s (%s)", pkg, name, e.Why, e.Alt, Doc)
		}
	}
	return ""
}
