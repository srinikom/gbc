//go:build !gbc

package runtime

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func gosched() { panic("runtime: gosched is implemented by the GBC runtime") }

func numGoroutine() int64 { panic("runtime: numGoroutine is implemented by the GBC runtime") }

func gomaxprocs() int64 { panic("runtime: gomaxprocs is implemented by the GBC runtime") }

func goos() string { panic("runtime: goos is implemented by the GBC runtime") }

func goarch() string { panic("runtime: goarch is implemented by the GBC runtime") }

func memAllocs() int64 { panic("runtime: memAllocs is implemented by the GBC runtime") }

func memFrees() int64 { panic("runtime: memFrees is implemented by the GBC runtime") }

func memBytes() int64 { panic("runtime: memBytes is implemented by the GBC runtime") }
