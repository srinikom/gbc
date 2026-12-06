//go:build gbc

package syslog

// Externs (runtime/gbc_std.h): results >= 0, or -errno.

func sysDialUnix(path ref[string], stream bool) int // a connected Unix socket (stream or datagram), counted as open
func sysWrite(fd int, p view[byte]) int             // writes all of p
func sysClose(fd int) int
