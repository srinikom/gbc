// gocompat
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// codeErr is a comparable error stored as a value: == compares its fields.
type codeErr struct{ code int }

func (e codeErr) Error() string { return fmt.Sprintf("code %d", e.code) }

// ptrErr is stored as a pointer: == compares addresses.
type ptrErr struct{ code int }

func (e *ptrErr) Error() string { return fmt.Sprintf("ptr %d", e.code) }

// strErr is a named string error.
type strErr string

func (e strErr) Error() string { return string(e) }

//gbc:param e=own
func wrapped(e error) error { return fmt.Errorf("op: %w", e) }

func main() {
	fmt.Println(errors.Is(syscall.ETIMEDOUT, syscall.ETIMEDOUT))
	fmt.Println(errors.Is(syscall.ETIMEDOUT, syscall.EPIPE))
	var e error = syscall.EPIPE
	fmt.Println(e == syscall.EPIPE, e != syscall.EPIPE, syscall.ECONNRESET == e)
	fmt.Println(errors.Is(wrapped(syscall.ECONNREFUSED), syscall.ECONNREFUSED))
	fmt.Println(errors.Is(wrapped(wrapped(syscall.ENOENT)), syscall.ENOENT))
	fmt.Println(errors.Is(wrapped(syscall.ENOENT), fs.ErrNotExist))
	fmt.Println(errors.Is(wrapped(codeErr{3}), codeErr{3}), errors.Is(wrapped(codeErr{3}), codeErr{4}))
	fmt.Println(errors.Is(strErr("a"), strErr("a")), errors.Is(strErr("a"), strErr("b")))
	en := syscall.EPIPE
	se := strErr("a")
	var es error = strErr("a")
	fmt.Println(e == en, es == se, es != se, es == strErr("b"), e == es)
	var ce error = codeErr{5}
	fmt.Println(ce == error(codeErr{5}), ce == error(codeErr{6}))
	fmt.Println(errors.Is(&ptrErr{1}, &ptrErr{1}))
	p := &ptrErr{2}
	var pe error = p
	fmt.Println(errors.Is(pe, pe))
	fmt.Println(errors.Is(errors.New("x"), errors.New("x")))
	// different types with the same underlying value are not equal
	fmt.Println(errors.Is(strErr("broken pipe"), syscall.EPIPE))

	// os errors wrap syscall.Errno
	_, err := os.Open("/nonexistent/file")
	fmt.Println(errors.Is(err, syscall.ENOENT), errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.EACCES))
	var errno syscall.Errno
	if errors.As(err, &errno) {
		fmt.Println("errno", errno.Error())
	}
	err = os.Mkdir("/", 0o755)
	fmt.Println(errors.Is(err, syscall.EEXIST), os.IsExist(err))
	err = os.Rename("/nonexistent/a", "/nonexistent/b")
	fmt.Println(errors.Is(err, syscall.ENOENT))
	r, w, _ := os.Pipe()
	r.Close()
	_, err = w.Write([]byte("x"))
	fmt.Println(errors.Is(err, syscall.EPIPE))
	w.Close()
}
