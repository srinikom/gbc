// gocompat
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// A dial to a closed port wraps syscall.ECONNREFUSED in an
// *os.SyscallError, as Go's; an error compared with a syscall.Errno
// constant compares the values.
func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)
		return
	}
	addr := l.Addr().String()
	l.Close()
	_, err = net.Dial("tcp", addr)
	fmt.Println(errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ECONNRESET))
	var se *os.SyscallError
	if errors.As(err, &se) {
		fmt.Println(se.Syscall, se.Err)
	}
	var e error = syscall.EINTR
	if e == syscall.EINTR {
		fmt.Println("eintr")
	}
	if syscall.EAGAIN != e {
		fmt.Println("not eagain")
	}
}
