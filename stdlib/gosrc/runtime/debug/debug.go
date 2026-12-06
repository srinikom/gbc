// Package debug: GBC standard library (docs/design/0064-out-of-scope-
// packages.md, docs/design/0068-os-runtime-extras.md decision 5).
//
// The parts of Go's package that mean something in a program without
// a tracing garbage collector or recorded call frames: GBC frees a value
// when its owner goes away, its goroutine stacks have a fixed size, and
// it prints no tracebacks. The settings Go's runtime honours are
// recorded and returned as Go returns them, without effect.
// WriteHeapDump, SetPanicOnFault and SetCrashOutput are not provided by
// design (0064).
//
// Written in Go and lowered by go run ./stdlib/lower (M85 T2, M84 T2);
// the externs are in extern_gbc.go.
package debug

import (
	"os"
	"sync"
	"time"
)

// FreeOSMemory returns the C allocator's free memory to the operating
// system (glibc's malloc_trim). Go forces a garbage collection first;
// GBC has nothing to collect: memory is freed when its owner goes away.
func FreeOSMemory() { freeOSMemory() }

// SetGCPercent ignores percent and returns -1, Go's value for "garbage
// collection disabled": GBC never runs a collector. Unlike Go, it does
// not return the previous setting (Go's default is 100).
func SetGCPercent(percent int) int {
	return -1
}

// settingsMu guards settings: the recorded values, initially Go's
// defaults on 64-bit systems.
var settingsMu sync.Mutex
var settings = recorded{maxStack: 1000000000, maxThreads: 10000, memoryLimit: 1<<63 - 1}

type recorded struct {
	maxStack    int
	maxThreads  int
	memoryLimit int64
}

// SetMaxStack records the maximum size of a goroutine's stack and
// returns the previous setting (initially 1 GB, Go's). It has no effect:
// GBC goroutine stacks have a fixed size with a guard area
// (GBC_STACK, docs/design/0033-guard-regions.md), and running past it
// stops the program as Go's limit does.
func SetMaxStack(bytes int) int {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	prev := settings.maxStack
	settings.maxStack = bytes
	return prev
}

// SetMaxThreads records the maximum number of operating system threads
// and returns the previous setting (initially 10000, Go's). It has no
// effect: GBC runs goroutines on a fixed pool of worker threads
// (GBC_MAXPROCS).
func SetMaxThreads(threads int) int {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	prev := settings.maxThreads
	settings.maxThreads = threads
	return prev
}

// SetMemoryLimit records a soft memory limit and returns the previous
// one (initially math.MaxInt64, Go's "no limit"); a negative limit only
// reads it. It has no effect: Go's limit paces its garbage collector,
// and GBC has none.
func SetMemoryLimit(limit int64) int64 {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	prev := settings.memoryLimit
	if limit >= 0 {
		settings.memoryLimit = limit
	}
	return prev
}

// SetTraceback accepts Go's traceback levels and has no effect: a GBC
// program prints the panic value and no goroutine stacks.
//
//gbc:param level=ref
func SetTraceback(level string) {}

// Stack returns what GBC knows of the calling goroutine's stack: Go's
// first line without a goroutine number, and a line saying that call
// frames are not recorded (a debugger shows them: gbc build -g).
func Stack() []byte {
	return []byte("goroutine [running]:\n\t(call frames are not recorded by GBC programs)\n")
}

// PrintStack prints Stack to standard error.
func PrintStack() {
	os.Stderr.Write(Stack())
}

// GCStats collect information about recent garbage collections.
type GCStats struct {
	LastGC         time.Time       // time of last collection
	NumGC          int64           // number of garbage collections
	PauseTotal     time.Duration   // total pause for all collections
	Pause          []time.Duration // pause history, most recent first
	PauseEnd       []time.Time     // pause end times history, most recent first
	PauseQuantiles []time.Duration
}

// ReadGCStats reads statistics about garbage collection into stats: in
// GBC none ran, so it reports what Go reports before its first
// collection (LastGC is the Unix epoch, every count zero, the histories
// empty, the quantiles cleared).
func ReadGCStats(stats *GCStats) {
	stats.LastGC = time.Unix(0, 0)
	stats.NumGC = 0
	stats.PauseTotal = 0
	stats.Pause = nil
	stats.PauseEnd = nil
	for i := range stats.PauseQuantiles {
		stats.PauseQuantiles[i] = 0
	}
}
