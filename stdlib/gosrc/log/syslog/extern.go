//go:build !gbc

package syslog

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

//gbc:param path=ref
func sysDialUnix(path string, stream bool) int {
	panic("syslog: sysDialUnix is implemented by the GBC runtime")
}

//gbc:param p=view
func sysWrite(fd int, p []byte) int { panic("syslog: sysWrite is implemented by the GBC runtime") }

func sysClose(fd int) int { panic("syslog: sysClose is implemented by the GBC runtime") }
