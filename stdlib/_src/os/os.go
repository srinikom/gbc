// Package os: GBC standard library (docs/design/0015-stdlib-io.md).
//
// A *File owns its descriptor: it is closed when the File is destroyed
// (end of scope, early return, panic unwinding) unless Close closed it
// first. Read and Write take a shared receiver, so several borrows (and
// bufio wrappers) may use one file, as in Go.
package os

import (
	"errors"
	"io"
)

// Externs (runtime/gbc_std.h): results >= 0, or -errno.

func sysOpen(path ref[string], flag int, perm uint32) int
func sysRead(fd int, p mutview[byte]) int
func sysWrite(fd int, p view[byte]) int
func sysWriteString(fd int, s ref[string]) int
func sysClose(fd int) int
func sysUnlink(path ref[string]) int
func sysGetenv(key ref[string]) string
func sysHasenv(key ref[string]) bool
func sysArgc() int
func sysArg(i int) string
func sysExit(code int)

// Flags to OpenFile (Linux values, as in Go).
const (
	O_RDONLY int = 0x0
	O_WRONLY int = 0x1
	O_RDWR   int = 0x2
	O_APPEND int = 0x400
	O_CREATE int = 0x40
	O_EXCL   int = 0x80
	O_SYNC   int = 0x101000
	O_TRUNC  int = 0x200
)

// A FileMode holds permission bits.
type FileMode uint32

const ModePerm FileMode = 0o777

// Portable errors (Go's io/fs messages).
var (
	ErrInvalid    = errors.New("invalid argument")
	ErrPermission = errors.New("permission denied")
	ErrExist      = errors.New("file already exists")
	ErrNotExist   = errors.New("file does not exist")
	ErrClosed     = errors.New("file already closed")
)

// An Errno is an operating-system error number (Go's syscall.Errno, an int in GBC: there is no uintptr).
type Errno int

const (
	errEPERM        Errno = 1
	errENOENT       Errno = 2
	errEINTR        Errno = 4
	errEIO          Errno = 5
	errEBADF        Errno = 9
	errEACCES       Errno = 13
	errEEXIST       Errno = 17
	errENOTDIR      Errno = 20
	errEISDIR       Errno = 21
	errEINVAL       Errno = 22
	errEMFILE       Errno = 24
	errENOSPC       Errno = 28
	errEROFS        Errno = 30
	errEPIPE        Errno = 32
	errENAMETOOLONG Errno = 36
	errENOTEMPTY    Errno = 39
	errELOOP        Errno = 40
)

func (e Errno) Error() string {
	switch e {
	case errEPERM:
		return "operation not permitted"
	case errENOENT:
		return "no such file or directory"
	case errEINTR:
		return "interrupted system call"
	case errEIO:
		return "input/output error"
	case errEBADF:
		return "bad file descriptor"
	case errEACCES:
		return "permission denied"
	case errEEXIST:
		return "file exists"
	case errENOTDIR:
		return "not a directory"
	case errEISDIR:
		return "is a directory"
	case errEINVAL:
		return "invalid argument"
	case errEMFILE:
		return "too many open files"
	case errENOSPC:
		return "no space left on device"
	case errEROFS:
		return "read-only file system"
	case errEPIPE:
		return "broken pipe"
	case errENAMETOOLONG:
		return "file name too long"
	case errENOTEMPTY:
		return "directory not empty"
	case errELOOP:
		return "too many levels of symbolic links"
	}
	return "errno " + itoa(int(e))
}

// Is reports whether the errno corresponds to one of the portable errors
// (errors.Is(&err, &os.ErrNotExist)).
func (e Errno) Is(target ref[error]) bool {
	switch e {
	case errEACCES, errEPERM:
		return target == ErrPermission
	case errEEXIST, errENOTEMPTY:
		return target == ErrExist
	case errENOENT:
		return target == ErrNotExist
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// PathError records an error and the operation and file path that
// caused it.
type PathError struct {
	Op   string
	Path string
	Err  error
}

func (e ref[PathError]) Error() string { return e.Op + " " + e.Path + ": " + e.Err.Error() }

// Unwrap returns the underlying error (docs/design/0028-error-wrapping.md):
// errors.Is reaches the errno and its Is method through it.
func (e ref[PathError]) Unwrap() ref[error] { return &e.Err }

func pathErr(op string, path ref[string], errno int) error {
	e := new(Errno) // an owned interface holds a box
	*e = Errno(errno)
	return &PathError{Op: op, Path: clone(*path), Err: e}
}

// IsNotExist reports whether err reports that a file does not exist.
func IsNotExist(err ref[error]) bool { return errors.Is(err, &ErrNotExist) }

// IsExist reports whether err reports that a file already exists.
func IsExist(err ref[error]) bool { return errors.Is(err, &ErrExist) }

// IsPermission reports whether err reports a permission problem.
func IsPermission(err ref[error]) bool { return errors.Is(err, &ErrPermission) }

// File is an open file descriptor.
type File struct {
	h          int // descriptor + 1; 0 once closed (and in a zero File)
	name       string
	std        bool // Stdin, Stdout, Stderr: never closed by GBC
	appendMode bool // opened with O_APPEND (WriteAt is refused)
	dirpos     int  // directory entries ReadDir has returned
}

// Standard input, output and error (read-only package-level variables).
var (
	Stdin  = &File{h: 1, name: "/dev/stdin", std: true}
	Stdout = &File{h: 2, name: "/dev/stdout", std: true}
	Stderr = &File{h: 3, name: "/dev/stderr", std: true}
)

// Args holds the command-line arguments, starting with the program name.
var Args = makeArgs()

func makeArgs() []string {
	n := sysArgc()
	a := make([]string, 0, n)
	for i := 0; i < n; i++ {
		a = append(a, sysArg(i))
	}
	return a
}

// Name returns the name of the file as presented to Open.
func (f ref[File]) Name() string { return clone(f.name) }

// Fd returns the file descriptor (-1 once closed).
func (f ref[File]) Fd() int { return f.h - 1 }

// Read reads up to len(p) bytes; at end of file it returns 0, io.EOF.
func (f ref[File]) Read(p mutview[byte]) (int, error) {
	if f.h == 0 {
		return 0, &PathError{Op: "read", Path: clone(f.name), Err: ErrClosed}
	}
	if len(p) == 0 {
		return 0, nil
	}
	n := sysRead(f.h-1, p)
	if n < 0 {
		return 0, pathErr("read", &f.name, -n)
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// Write writes all of p.
func (f ref[File]) Write(p view[byte]) (int, error) {
	if f.h == 0 {
		return 0, &PathError{Op: "write", Path: clone(f.name), Err: ErrClosed}
	}
	n := sysWrite(f.h-1, p)
	if n < 0 {
		return 0, pathErr("write", &f.name, -n)
	}
	return n, nil
}

// WriteString writes all of s.
func (f ref[File]) WriteString(s ref[string]) (int, error) {
	if f.h == 0 {
		return 0, &PathError{Op: "write", Path: clone(f.name), Err: ErrClosed}
	}
	n := sysWriteString(f.h-1, s)
	if n < 0 {
		return 0, pathErr("write", &f.name, -n)
	}
	return n, nil
}

// Close closes the file; a second Close returns ErrClosed.
func (f mut[File]) Close() error {
	if f.h == 0 {
		return &PathError{Op: "close", Path: clone(f.name), Err: ErrClosed}
	}
	if f.std {
		f.h = 0 // the process's standard streams stay open
		return nil
	}
	r := sysClose(f.h - 1)
	f.h = 0
	if r < 0 {
		return pathErr("close", &f.name, -r)
	}
	return nil
}

// Drop closes the descriptor if it is still open (errors are ignored;
// call Close to see them).
func (f mut[File]) Drop() {
	if f.h != 0 && !f.std {
		sysClose(f.h - 1)
		f.h = 0
	}
}

// OpenFile opens the named file with the given flags (O_RDONLY etc.)
// and, when creating it, permissions.
func OpenFile(name ref[string], flag int, perm FileMode) (*File, error) {
	fd := sysOpen(name, flag, uint32(perm&ModePerm))
	if fd < 0 {
		return nil, pathErr("open", name, -fd)
	}
	return &File{h: fd + 1, name: clone(*name), appendMode: flag&O_APPEND != 0}, nil
}

// Open opens the named file for reading.
func Open(name ref[string]) (*File, error) { return OpenFile(name, O_RDONLY, 0) }

// Create creates or truncates the named file (mode 0666 before umask).
func Create(name ref[string]) (*File, error) {
	return OpenFile(name, O_RDWR|O_CREATE|O_TRUNC, 0o666)
}

// ReadFile reads the whole named file.
func ReadFile(name ref[string]) ([]byte, error) {
	f, err := Open(name)
	if err != nil {
		return nil, err
	}
	var b []byte
	var chunk [8192]byte
	for {
		n, err := f.Read(mut(chunk[:]))
		if n > 0 {
			b = append(b, chunk[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				return b, nil
			}
			return b, err
		}
	}
}

// WriteFile writes data to the named file, creating it with perm if
// necessary and truncating it otherwise.
func WriteFile(name ref[string], data view[byte], perm FileMode) error {
	f, err := OpenFile(name, O_WRONLY|O_CREATE|O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err != nil {
		return err
	}
	return f.Close()
}

// Remove removes the named file or (empty) directory.
func Remove(name ref[string]) error {
	if e := removeErr(name); e != 0 {
		return pathErr("remove", name, e)
	}
	return nil
}

// Getenv returns the value of the environment variable key ("" if unset).
func Getenv(key ref[string]) string { return sysGetenv(key) }

// LookupEnv returns the value of key and whether it is set.
func LookupEnv(key ref[string]) (string, bool) {
	if !sysHasenv(key) {
		return "", false
	}
	return sysGetenv(key), true
}

// Exit exits the program with the given status code immediately:
// deferred calls and destructors do not run, and the leak check is
// skipped.
func Exit(code int) { sysExit(code) }
