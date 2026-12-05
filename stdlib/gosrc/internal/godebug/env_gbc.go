//go:build gbc

package godebug

// getenv returns the value of environment variable key ("" if unset):
// the runtime's os.Getenv (runtime/gbc_std.h); the result is owned.
func getenv(key ref[string]) string
