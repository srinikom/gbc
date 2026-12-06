// Package runtime: GBC standard library (docs/design/0017-scheduler.md).
//
// Scheduler queries, Gosched and GC. Everything else in Go's runtime
// package (GC control, stack traces, finalizers, LockOSThread) has no
// GBC equivalent and is not provided; SetFinalizer, AddCleanup and
// KeepAlive are rejected by design (docs/design/0064-out-of-scope-packages.md).
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T5); the
// externs are in extern_gbc.go.
package runtime

// Gosched yields the processor, allowing other goroutines to run. GBC
// schedules cooperatively: a goroutine that loops without blocking
// should call Gosched so others on the same worker thread can run.
func Gosched() { gosched() }

// GC returns at once. Go runs a garbage collection and blocks until it
// finishes; GBC has no garbage collector: a value is freed when its
// owner goes away, so there is nothing to collect
// (docs/design/0064-out-of-scope-packages.md).
func GC() {}

// NumGoroutine returns the number of goroutines that currently exist.
func NumGoroutine() int { return int(numGoroutine()) }

// GOMAXPROCS returns the number of worker threads that may run
// goroutines at the same time (GBC_MAXPROCS, default: the number of
// CPUs). Unlike Go, it cannot be changed at run time; the argument must
// be 0 (query).
func GOMAXPROCS(n int) int {
	if n != 0 {
		panic("runtime.GOMAXPROCS: GBC cannot change the number of worker threads at run time; set GBC_MAXPROCS")
	}
	return int(gomaxprocs())
}

// GOOS and GOARCH are the target operating system and architecture
// the program was compiled for (M41 T7). They are variables, not
// constants as in Go: GBC reads them from the C compiler's target.
var (
	GOOS   = goos()
	GOARCH = goarch()
)
