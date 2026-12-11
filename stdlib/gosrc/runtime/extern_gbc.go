//go:build gbc

package runtime

// Externs (runtime/gbc_std.h).

func gosched()
func numGoroutine() int64
func gomaxprocs() int64
func goos() string
func goarch() string

// The counting allocator's totals (runtime/gbc_std.h): the calling
// goroutine's counts plus those of goroutines that have exited.
func memAllocs() int64
func memFrees() int64
func memBytes() int64
