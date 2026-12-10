//go:build !gbc

package net

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func sysSocket(family int, dual bool) int {
	panic("net: sysSocket is implemented by the GBC runtime")
}

//gbc:param ip=view
func sysBind(fd int, ip []byte, port int) int {
	panic("net: sysBind is implemented by the GBC runtime")
}

func sysListen(fd int) int {
	panic("net: sysListen is implemented by the GBC runtime")
}

func sysAccept(fd int) int {
	panic("net: sysAccept is implemented by the GBC runtime")
}

//gbc:param ip=view
func sysConnect(fd int, ip []byte, port int) int {
	panic("net: sysConnect is implemented by the GBC runtime")
}

//gbc:param p=mutview
func sysRead(fd int, p []byte) int {
	panic("net: sysRead is implemented by the GBC runtime")
}

//gbc:param p=view
func sysWrite(fd int, p []byte) int {
	panic("net: sysWrite is implemented by the GBC runtime")
}

func sysShutdown(fd int) int {
	panic("net: sysShutdown is implemented by the GBC runtime")
}

func sysClose(fd int) int {
	panic("net: sysClose is implemented by the GBC runtime")
}

func sysAddr(fd int, peer bool) []byte {
	panic("net: sysAddr is implemented by the GBC runtime")
}

func sysHasIPv6() bool {
	panic("net: sysHasIPv6 is implemented by the GBC runtime")
}

func sysInterfaces() []byte {
	panic("net: sysInterfaces is implemented by the GBC runtime")
}
