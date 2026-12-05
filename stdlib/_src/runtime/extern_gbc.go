//go:build gbc

package runtime

// Externs (runtime/gbc_std.h).

func gosched()
func numGoroutine() int64
func gomaxprocs() int64
func goos() string
func goarch() string
