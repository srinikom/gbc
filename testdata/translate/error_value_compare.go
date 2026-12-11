package main

import (
	"errors"
	"fmt"
	"syscall"
)

// strErr is a named string error.
type strErr string

func (e strErr) Error() string { return string(e) }

// An error compared with a value of a basic type implementing error:
// the value is converted to an error (cloned when it is a string
// variable), and the comparison is Go's == of two interfaces.
func main() {
	var e error = syscall.EINTR
	fmt.Println(e == syscall.EINTR, syscall.EAGAIN != e)
	en := syscall.EINTR
	fmt.Println(e == en)
	var s error = strErr("x")
	v := strErr("x")
	fmt.Println(s == v, s == strErr("y"), v.Error())
	fmt.Println(errors.Is(e, syscall.EINTR))
}
