package driver_test

import "testing"

// TestStdDifferentialSyscall: syscall's and os's process identity calls,
// Exit, and Errno's constants, messages, Is, Temporary and Timeout (M84
// T1, docs/design/0068-os-runtime-extras.md decision 1).
func TestStdDifferentialSyscall(t *testing.T) {
	goDiffRun(t, syscallProg)
}

const syscallProg = `package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

func main() {
	fmt.Println("pid", syscall.Getpid() == os.Getpid(), syscall.Getpid() > 0)
	fmt.Println("ppid", syscall.Getppid(), os.Getppid())
	fmt.Println("uid", syscall.Getuid(), os.Getuid())
	fmt.Println("euid", syscall.Geteuid(), os.Geteuid())
	fmt.Println("gid", syscall.Getgid(), os.Getgid())
	fmt.Println("egid", syscall.Getegid(), os.Getegid())
	fmt.Println("pagesize", syscall.Getpagesize(), os.Getpagesize())
	g1, err1 := syscall.Getgroups()
	g2, err2 := os.Getgroups()
	fmt.Println("groups", g1, err1, g2, err2)

	for e := 0; e <= 134; e++ {
		err := syscall.Errno(e)
		fmt.Printf("%d %q temp=%v timeout=%v\n", e, err.Error(), err.Temporary(), err.Timeout())
	}
	all := []syscall.Errno{syscall.E2BIG, syscall.EACCES, syscall.EADDRINUSE, syscall.EADDRNOTAVAIL,
		syscall.EAFNOSUPPORT, syscall.EAGAIN, syscall.EALREADY, syscall.EBADF, syscall.EBUSY,
		syscall.ECANCELED, syscall.ECHILD, syscall.ECONNABORTED, syscall.ECONNREFUSED,
		syscall.ECONNRESET, syscall.EDEADLK, syscall.EDESTADDRREQ, syscall.EDOM, syscall.EDQUOT,
		syscall.EEXIST, syscall.EFAULT, syscall.EFBIG, syscall.EHOSTDOWN, syscall.EHOSTUNREACH,
		syscall.EIDRM, syscall.EILSEQ, syscall.EINPROGRESS, syscall.EINTR, syscall.EINVAL,
		syscall.EIO, syscall.EISCONN, syscall.EISDIR, syscall.ELOOP, syscall.EMFILE,
		syscall.EMLINK, syscall.EMSGSIZE, syscall.ENAMETOOLONG, syscall.ENETDOWN,
		syscall.ENETRESET, syscall.ENETUNREACH, syscall.ENFILE, syscall.ENOBUFS, syscall.ENODEV,
		syscall.ENOENT, syscall.ENOEXEC, syscall.ENOLCK, syscall.ENOMEM, syscall.ENOSPC,
		syscall.ENOSYS, syscall.ENOTCONN, syscall.ENOTDIR, syscall.ENOTEMPTY, syscall.ENOTSOCK,
		syscall.ENOTSUP, syscall.ENOTTY, syscall.ENXIO, syscall.EOPNOTSUPP, syscall.EOVERFLOW,
		syscall.EPERM, syscall.EPIPE, syscall.EPROTO, syscall.EPROTONOSUPPORT, syscall.ERANGE,
		syscall.EROFS, syscall.ESPIPE, syscall.ESRCH, syscall.ESTALE, syscall.ETIMEDOUT,
		syscall.ETXTBSY, syscall.EWOULDBLOCK, syscall.EXDEV}
	for _, e := range all {
		var err error = e
		fmt.Println(int(e), e, errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrExist),
			errors.Is(err, fs.ErrPermission), errors.Is(err, os.ErrNotExist))
	}
	fmt.Println(syscall.Kill(syscall.Getpid(), 0))
	fmt.Println("exiting")
	syscall.Exit(0)
	fmt.Println("not reached")
}
`
