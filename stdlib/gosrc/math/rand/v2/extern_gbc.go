//go:build gbc

package rand

// Externs (runtime/gbc_std.h).

// sysSeed returns a seed mixed from the clock, the process id and a
// counter (not cryptographically random).
func sysSeed() int64
