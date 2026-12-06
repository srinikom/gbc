//go:build gbc

package debug

// Externs (runtime/gbc_std.h).

func modinfo() string // the build information the driver recorded (owned copy), or ""
func freeOSMemory()   // malloc_trim(0) where the C library has it
