//go:build !gbc

package syscall

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func sysExec(path string, argv []byte, env []byte) int {
	panic("syscall: sysExec is implemented by the GBC runtime")
}

func sysKill(pid int, sig int) int {
	panic("syscall: sysKill is implemented by the GBC runtime")
}

func sysGetpid() int {
	panic("syscall: sysGetpid is implemented by the GBC runtime")
}

func sysGetppid() int { panic("syscall: sysGetppid is implemented by the GBC runtime") }

func sysGetid(which int) int { panic("syscall: sysGetid is implemented by the GBC runtime") }

func sysGetpagesize() int { panic("syscall: sysGetpagesize is implemented by the GBC runtime") }

func sysNgroups() int { panic("syscall: sysNgroups is implemented by the GBC runtime") }

//gbc:param p=mutview
func sysGetgroups(p []byte) int { panic("syscall: sysGetgroups is implemented by the GBC runtime") }

func sysExit(code int) { panic("syscall: sysExit is implemented by the GBC runtime") }
