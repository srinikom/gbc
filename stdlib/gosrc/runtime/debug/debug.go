// Package debug: GBC standard library (docs/design/0064-out-of-scope-packages.md).
//
// Only the garbage-collector knobs common Go code calls are provided,
// with their meaning in a program without a tracing garbage collector:
// GBC frees a value when its owner goes away. The rest of Go's package
// (Stack, ReadBuildInfo, SetMemoryLimit, ...) is not provided yet.
//
// Written in Go and lowered by go run ./stdlib/lower (M85 T2).
package debug

// FreeOSMemory returns at once. Go forces a garbage collection and
// returns as much memory to the operating system as possible; GBC has
// nothing to collect, and memory freed by the program goes back to the
// C allocator, whose policy decides when the OS gets it.
func FreeOSMemory() {}

// SetGCPercent ignores percent and returns -1, Go's value for "garbage
// collection disabled": GBC never runs a collector. Unlike Go, it does
// not return the previous setting (Go's default is 100).
func SetGCPercent(percent int) int {
	return -1
}
