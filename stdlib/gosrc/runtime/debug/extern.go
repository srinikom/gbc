//go:build !gbc

package debug

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func modinfo() string { panic("debug: modinfo is implemented by the GBC runtime") }

func freeOSMemory() { panic("debug: freeOSMemory is implemented by the GBC runtime") }
