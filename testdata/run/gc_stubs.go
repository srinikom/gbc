// gocompat

package main

// Calls Go programs make into the garbage collector and FIPS 140-3
// mode, which GBC provides with their meaning in a program without a
// tracing GC (M85, docs/design/0064-out-of-scope-packages.md decision
// 4): runtime.GC returns at once, debug.FreeOSMemory only trims
// malloc's free memory (M84, 0068 decision 5), the FIPS mode
// is off. Output equals go run's (GODEBUG unset).

import (
	"crypto/fips140"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

type buffer struct{ parts []string }

func fill(n int) *buffer {
	b := &buffer{}
	for i := 0; i < n; i++ {
		b.parts = append(b.parts, strings.Repeat("x", i))
	}
	return b
}

func main() {
	total := 0
	for round := 0; round < 3; round++ {
		b := fill(100)
		total += len(b.parts)
		runtime.GC()
	}
	debug.FreeOSMemory()
	old := debug.SetGCPercent(50) // save and restore: same behaviour as Go
	debug.SetGCPercent(old)
	fmt.Println("total", total)

	fmt.Println("fips140 enabled:", fips140.Enabled())
	fmt.Println("fips140 enforced:", fips140.Enforced())
	fmt.Println("fips140 version:", fips140.Version())
	calls := 0
	fips140.WithoutEnforcement(func() {
		calls++
		fips140.WithoutEnforcement(func() { calls++ })
	})
	fmt.Println("calls:", calls)
}
