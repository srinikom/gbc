package main

// SyscallConn of files, connections and listeners is out of scope by
// design (M99 T15, docs/design/0078-os-net-http-slog-coverage.md, the
// member table of docs/design/0064-out-of-scope-packages.md): a
// syscall.RawConn hands the raw descriptor to a callback.

import (
	"fmt"
	"net"
	"os"
)

func file() {
	f, err := os.Open("/dev/null")
	if err != nil {
		return
	}
	defer f.Close()
	rc, err := f.SyscallConn() // ERROR unsupported "os.File.SyscallConn is not provided by GBC by design: it hands the raw descriptor to a callback (a syscall.RawConn) that could only use it through system calls GBC does not provide; use the File methods"
	fmt.Println(rc != nil, err)
}

func conn() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	defer ln.Close()
	tl := ln.(*net.TCPListener)
	rc, err := tl.SyscallConn() // ERROR unsupported "net.TCPListener.SyscallConn is not provided by GBC by design: it hands the raw descriptor to a callback (a syscall.RawConn) that could only use it through system calls GBC does not provide; use the typed methods"
	fmt.Println(rc != nil, err)
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		return
	}
	defer c.Close()
	rc2, err := c.(*net.TCPConn).SyscallConn() // ERROR unsupported "net.TCPConn.SyscallConn is not provided by GBC by design"
	fmt.Println(rc2 != nil, err)
}

func main() {
	file()
	conn()
}
