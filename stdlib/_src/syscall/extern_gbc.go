//go:build gbc

package syscall

// Externs (runtime/gbc_std.h).

func sysExec(path ref[string], argv view[byte], env view[byte]) int // only returns on failure: -errno
func sysKill(pid int, sig int) int
func sysGetpid() int
func sysGetppid() int
func sysGetid(which int) int // 0 uid, 1 euid, 2 gid, 3 egid
func sysGetpagesize() int
func sysNgroups() int                  // the number of supplementary groups, or -errno
func sysGetgroups(p mutview[byte]) int // fills p with 4-byte little-endian ids: the number written, or -errno (-EINVAL: p too short)
func sysExit(code int)
