package os

// More of File, Pipe, SameFile and the error helpers
// (docs/design/0078-os-net-http-slog-coverage.md decision 4). Each
// system call is one narrow extern (extern_gbc.go) taking integers.

import "io"

// Pipe returns a connected pair of Files; reads from r return bytes
// written to w. Each File owns one descriptor (both close-on-exec).
func Pipe() (*File, *File, error) {
	p := sysPipe()
	if p < 0 {
		return nil, nil, NewSyscallError("pipe2", newErrno(Errno(-p)))
	}
	r := &File{h: int(p&0xffffffff) + 1, name: "|0"}
	w := &File{h: int(p>>32) + 1, name: "|1"}
	return r, w, nil
}

// nextNames returns the names of the directory's next entries (at most
// n if n > 0; io.EOF when there are none left) in directory order.
func (f *File) nextNames(n int) ([]string, error) {
	if f.h == 0 {
		return nil, &PathError{Op: "readdirent", Path: f.name, Err: ErrClosed}
	}
	b := sysFReadDir(f.h - 1)
	all, e := dirEntries(b, f.name)
	if e != 0 {
		return nil, pathErr("readdirent", f.name, e)
	}
	var out []string
	for i := range all {
		if i < f.dirpos {
			continue
		}
		if n > 0 && len(out) == n {
			break
		}
		out = append(out, all[i].Name())
	}
	f.dirpos += len(out)
	if n > 0 && len(out) == 0 {
		return out, io.EOF
	}
	return out, nil
}

// Readdirnames reads the directory's next names in directory order: n >
// 0 returns at most n names per call (io.EOF after the last), n <= 0
// all the rest. The slice is never nil.
func (f *File) Readdirnames(n int) ([]string, error) {
	names, err := f.nextNames(n)
	if names == nil {
		names = []string{}
	}
	return names, err
}

// Readdir is Readdirnames returning each entry's Lstat; an entry removed
// in between is skipped. The slice is never nil.
func (f *File) Readdir(n int) ([]FileInfo, error) {
	names, err := f.nextNames(n)
	infos := []FileInfo{}
	for i := range names {
		p := f.name + "/" + names[i]
		info, lerr := lstatNamed("lstat", p, names[i], false)
		if lerr != nil {
			if IsNotExist(lerr) {
				continue
			}
			return infos, lerr
		}
		infos = append(infos, info)
	}
	return infos, err
}

// ReadFrom implements io.ReaderFrom: it copies r to the file until
// io.EOF (an io.Copy loop; Go's copy_file_range and splice paths write
// the same bytes).
func (f *File) ReadFrom(r io.Reader) (int64, error) {
	if err := f.checkOpen("write"); err != nil {
		return 0, err
	}
	return io.Copy(f, r)
}

// WriteTo implements io.WriterTo: it copies the file to w until io.EOF.
func (f *File) WriteTo(w io.Writer) (int64, error) {
	if err := f.checkOpen("read"); err != nil {
		return 0, err
	}
	return io.Copy(w, f)
}

// Chdir changes the current working directory to the file, which must
// be a directory.
func (f *File) Chdir() error {
	if err := f.checkOpen("chdir"); err != nil {
		return err
	}
	if r := sysFchdir(f.h - 1); r < 0 {
		return pathErr("chdir", f.name, -r)
	}
	return nil
}

// syscallMode returns the Unix mode bits of a FileMode.
func syscallMode(i FileMode) uint32 {
	o := uint32(i.Perm())
	if i&ModeSetuid != 0 {
		o |= 0o4000
	}
	if i&ModeSetgid != 0 {
		o |= 0o2000
	}
	if i&ModeSticky != 0 {
		o |= 0o1000
	}
	return o
}

// Chmod changes the mode of the file to mode.
func (f *File) Chmod(mode FileMode) error {
	if err := f.checkOpen("chmod"); err != nil {
		return err
	}
	if r := sysFchmod(f.h-1, syscallMode(mode)); r < 0 {
		return pathErr("chmod", f.name, -r)
	}
	return nil
}

// Chown changes the numeric uid and gid of the file (-1 keeps a value).
func (f *File) Chown(uid, gid int) error {
	if err := f.checkOpen("chown"); err != nil {
		return err
	}
	if r := sysFchown(f.h-1, uid, gid); r < 0 {
		return pathErr("chown", f.name, -r)
	}
	return nil
}

// SameFile reports whether fi1 and fi2 describe the same file (the same
// device and inode); false for FileInfos this package did not make.
func SameFile(fi1, fi2 FileInfo) bool {
	fs1, ok1 := fi1.(*fileStat)
	fs2, ok2 := fi2.(*fileStat)
	if !ok1 || !ok2 {
		return false
	}
	return fs1.dev == fs2.dev && fs1.ino == fs2.ino
}

type timeout interface {
	Timeout() bool
}

func isTimeout(err error) bool {
	t, ok := err.(timeout)
	return ok && t.Timeout()
}

// IsTimeout reports whether err is known to report that a timeout
// occurred: err, or the error a *PathError, *LinkError or *SyscallError
// wraps, has a Timeout method returning true.
func IsTimeout(err error) bool {
	switch e := err.(type) {
	case *PathError:
		return isTimeout(e.Err)
	case *LinkError:
		return isTimeout(e.Err)
	case *SyscallError:
		return isTimeout(e.Err)
	}
	return isTimeout(err)
}

// Timeout reports whether the wrapped error is a timeout.
func (e *SyscallError) Timeout() bool { return isTimeout(e.Err) }

// NewSyscallError returns a *SyscallError with the given system call
// name and error, or nil if err is nil.
func NewSyscallError(syscall string, err error) error {
	if err == nil {
		return nil
	}
	return &SyscallError{Syscall: syscall, Err: err}
}

// Timeout reports whether the errno is a timeout (EAGAIN, ETIMEDOUT), as
// syscall.Errno's.
func (e Errno) Timeout() bool { return e == 11 || e == 110 }
