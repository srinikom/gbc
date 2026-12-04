//go:build gbc

package syscall

// Externs (runtime/gbc_std.h).

func sysExec(path ref[string], argv view[byte], env view[byte]) int // only returns on failure: -errno
func sysKill(pid int, sig int) int
func sysGetpid() int
