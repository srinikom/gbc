//go:build gbc

package net

// Externs (runtime/gbc_std.h, docs/design/0050-networking.md): results
// >= 0, or -errno. Calls that can wait (accept, connect, read, write)
// hand the processor over. An IP crosses as its 4 or 16 bytes.

func sysSocket(family int, dual bool) int // a descriptor, counted as open
func sysBind(fd int, ip view[byte], port int) int
func sysListen(fd int) int
func sysAccept(fd int) int // a descriptor, counted as open
func sysConnect(fd int, ip view[byte], port int) int
func sysRead(fd int, p mutview[byte]) int
func sysWrite(fd int, p view[byte]) int // writes all of p
func sysShutdown(fd int) int
func sysClose(fd int) int
func sysAddr(fd int, peer bool) []byte // [port hi, port lo, ip...], or empty
func sysHasIPv6() bool

// getifaddrs(3) encoded (interface.go): an owned byte slice, no pointer
// crosses (0078 decision 2)
func sysInterfaces() []byte
