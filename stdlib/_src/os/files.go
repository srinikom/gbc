package os

// Files, directories, the environment and process information
// (docs/design/0036-files-processes.md decision 1), with Go's signatures
// under 0015's conventions: paths are ref[string], buffers views.

import (
	"errors"
	"io"
	"time"
)

func sysStat(path ref[string], follow bool) []byte // [errno, st_mode, size, mtime s, ns]
func sysFstat(fd int) []byte
func sysReadDir(path ref[string]) []byte // [errno] then (type byte, name, NUL)...
func sysFReadDir(fd int) []byte
func sysMkdir(path ref[string], perm uint32) int
func sysRmdir(path ref[string]) int
func sysChdir(path ref[string]) int
func sysRename(from, to ref[string]) int
func sysGetwd() string
func sysSeek(fd int, off int64, whence int) int64
func sysFsync(fd int) int
func sysFtruncate(fd int, size int64) int
func sysTruncate(path ref[string], size int64) int
func sysPread(fd int, p mutview[byte], off int64) int
func sysPwrite(fd int, p view[byte], off int64) int
func sysSetenv(key, val ref[string]) int
func sysUnsetenv(key ref[string]) int
func sysEnviron() []byte // "k=v" NUL-terminated
func sysGetpid() int
func sysHostname() string
func sysExecutable() string
func sysRandom() int64

// File mode bits (Go's io/fs values).
const (
	ModeDir        FileMode = 1 << 31
	ModeAppend     FileMode = 1 << 30
	ModeExclusive  FileMode = 1 << 29
	ModeTemporary  FileMode = 1 << 28
	ModeSymlink    FileMode = 1 << 27
	ModeDevice     FileMode = 1 << 26
	ModeNamedPipe  FileMode = 1 << 25
	ModeSocket     FileMode = 1 << 24
	ModeSetuid     FileMode = 1 << 23
	ModeSetgid     FileMode = 1 << 22
	ModeCharDevice FileMode = 1 << 21
	ModeSticky     FileMode = 1 << 20
	ModeIrregular  FileMode = 1 << 19

	ModeType = ModeDir | ModeSymlink | ModeNamedPipe | ModeSocket | ModeDevice | ModeCharDevice | ModeIrregular
)

// String returns Go's ls-like form ("drwxr-xr-x", "-rw-r--r--").
func (m FileMode) String() string {
	const str = "dalTLDpSugct?"
	var buf [32]byte
	w := 0
	for i := 0; i < len(str); i++ {
		if m&(FileMode(1)<<uint(31-i)) != 0 {
			buf[w] = str[i]
			w++
		}
	}
	if w == 0 {
		buf[w] = '-'
		w++
	}
	const rwx = "rwxrwxrwx"
	for i := 0; i < len(rwx); i++ {
		if m&(FileMode(1)<<uint(8-i)) != 0 {
			buf[w] = rwx[i]
		} else {
			buf[w] = '-'
		}
		w++
	}
	return string(buf[:w])
}

// IsDir reports whether m describes a directory.
func (m FileMode) IsDir() bool { return m&ModeDir != 0 }

// IsRegular reports whether m describes a regular file.
func (m FileMode) IsRegular() bool { return m&ModeType == 0 }

// Perm returns the Unix permission bits.
func (m FileMode) Perm() FileMode { return m & ModePerm }

// Type returns the type bits.
func (m FileMode) Type() FileMode { return m & ModeType }

// A FileInfo describes a file (Go's fs.FileInfo without Sys).
type FileInfo interface {
	Name() string
	Size() int64
	Mode() FileMode
	ModTime() time.Time
	IsDir() bool
}

type fileStat struct {
	name    string
	size    int64
	mode    FileMode
	modTime time.Time
}

func (fs ref[fileStat]) Name() string       { return clone(fs.name) }
func (fs ref[fileStat]) Size() int64        { return fs.size }
func (fs ref[fileStat]) Mode() FileMode     { return fs.mode }
func (fs ref[fileStat]) ModTime() time.Time { return fs.modTime }
func (fs ref[fileStat]) IsDir() bool        { return fs.mode.IsDir() }

// A DirEntry is an entry read from a directory (Go's fs.DirEntry).
type DirEntry interface {
	Name() string
	IsDir() bool
	Type() FileMode
	Info() (FileInfo, error)
}

type dirEntry struct {
	dir  string
	name string
	typ  FileMode
}

func (d ref[dirEntry]) Name() string   { return clone(d.name) }
func (d ref[dirEntry]) IsDir() bool    { return d.typ.IsDir() }
func (d ref[dirEntry]) Type() FileMode { return d.typ }
func (d ref[dirEntry]) Info() (FileInfo, error) {
	p := joinPath(&d.dir, &d.name)
	return lstatNamed("lstat", &p, &d.name, false)
}

// String returns Go's form for printing a DirEntry ("d sub/", "- a.txt").
func (d ref[dirEntry]) String() string {
	t := "-"
	if d.typ != 0 {
		t = d.typ.String()[:1]
	}
	s := t + " " + clone(d.name)
	if d.typ.IsDir() {
		s += "/"
	}
	return s
}

func le64(b ref[[]byte], i int) int64 {
	var v uint64
	for k := 7; k >= 0; k-- {
		v = v<<8 | uint64((*b)[i+k])
	}
	return int64(v)
}

func modeFromUnix(m int64) FileMode {
	mode := FileMode(m & 0o777)
	switch m & 0o170000 {
	case 0o060000:
		mode |= ModeDevice
	case 0o020000:
		mode |= ModeDevice | ModeCharDevice
	case 0o040000:
		mode |= ModeDir
	case 0o010000:
		mode |= ModeNamedPipe
	case 0o120000:
		mode |= ModeSymlink
	case 0o140000:
		mode |= ModeSocket
	}
	if m&0o2000 != 0 {
		mode |= ModeSetgid
	}
	if m&0o4000 != 0 {
		mode |= ModeSetuid
	}
	if m&0o1000 != 0 {
		mode |= ModeSticky
	}
	return mode
}

// basename is the last element of path (Go's os.basename).
func basename(name ref[string]) string {
	i := len(*name) - 1
	for i > 0 && (*name)[i] == '/' {
		i--
	}
	end := i + 1
	for i--; i >= 0; i-- {
		if (*name)[i] == '/' {
			return (*name)[i+1 : end]
		}
	}
	return (*name)[:end]
}

func statInfo(b ref[[]byte], name string) FileInfo {
	return &fileStat{
		name:    name,
		size:    le64(b, 16),
		mode:    modeFromUnix(le64(b, 8)),
		modTime: time.Unix(le64(b, 24), le64(b, 32)),
	}
}

func lstatNamed(op string, path ref[string], name ref[string], follow bool) (FileInfo, error) {
	b := sysStat(path, follow)
	if e := le64(&b, 0); e != 0 {
		return nil, pathErr(op, path, int(e))
	}
	return statInfo(&b, clone(*name)), nil
}

// Stat returns a FileInfo describing the named file (following links).
func Stat(name ref[string]) (FileInfo, error) {
	base := basename(name)
	return lstatNamed("stat", name, &base, true)
}

// Lstat returns a FileInfo describing the named file; a symbolic link
// is described, not followed.
func Lstat(name ref[string]) (FileInfo, error) {
	base := basename(name)
	return lstatNamed("lstat", name, &base, false)
}

func joinPath(dir, name ref[string]) string {
	if len(*dir) > 0 && (*dir)[len(*dir)-1] == '/' {
		return *dir + *name
	}
	return *dir + "/" + *name
}

// dirEntries decodes sysReadDir's result: the entries and the errno.
func dirEntries(b ref[[]byte], dir ref[string]) ([]DirEntry, int) {
	if e := le64(b, 0); e != 0 {
		return nil, int(e)
	}
	var out []DirEntry
	i := 8
	for i < len(*b) {
		t := (*b)[i]
		j := i + 1
		for (*b)[j] != 0 {
			j++
		}
		var typ FileMode
		switch t {
		case 'd':
			typ = ModeDir
		case 'l':
			typ = ModeSymlink
		case 'o':
			typ = ModeIrregular
		}
		out = append(out, &dirEntry{dir: clone(*dir), name: string((*b)[i+1 : j]), typ: typ})
		i = j + 1
	}
	return out, 0
}

func sortEntries(es mut[[]DirEntry]) {
	// insertion sort by name (directories are usually small)
	for i := 1; i < len(*es); i++ {
		for j := i; j > 0; j-- {
			a, b := (*es)[j-1].Name(), (*es)[j].Name()
			if a <= b {
				break
			}
			(*es)[j-1], (*es)[j] = take((*es)[j]), take((*es)[j-1])
		}
	}
}

// ReadDir reads the named directory and returns its entries sorted by
// file name.
func ReadDir(name ref[string]) ([]DirEntry, error) {
	b := sysReadDir(name)
	es, e := dirEntries(&b, name)
	if e != 0 {
		return nil, pathErr("open", name, e)
	}
	sortEntries(mut(es))
	return es, nil
}

// Mkdir creates a directory with the given permission bits (before umask).
func Mkdir(name ref[string], perm FileMode) error {
	if r := sysMkdir(name, uint32(perm&ModePerm)); r < 0 {
		return pathErr("mkdir", name, -r)
	}
	return nil
}

// MkdirAll creates a directory and any missing parents; it does nothing
// if path is already a directory.
func MkdirAll(path ref[string], perm FileMode) error {
	if dir, err := Stat(path); err == nil {
		if dir.IsDir() {
			return nil
		}
		return pathErr("mkdir", path, int(errENOTDIR))
	}
	i := len(*path)
	for i > 0 && (*path)[i-1] == '/' {
		i--
	}
	j := i
	for j > 0 && (*path)[j-1] != '/' {
		j--
	}
	if j > 1 {
		parent := (*path)[:j-1]
		if err := MkdirAll(&parent, perm); err != nil {
			return err
		}
	}
	if err := Mkdir(path, perm); err != nil {
		if dir, err1 := Lstat(path); err1 == nil && dir.IsDir() {
			return nil
		}
		return err
	}
	return nil
}

// removeErr is Go's choice between unlink's and rmdir's errors.
func removeErr(name ref[string]) int {
	r := sysUnlink(name)
	if r == 0 {
		return 0
	}
	r1 := sysRmdir(name)
	if r1 == 0 {
		return 0
	}
	if -r1 != int(errENOTDIR) {
		return -r1
	}
	return -r
}

// RemoveAll removes path and any children it contains; a missing path
// is not an error.
func RemoveAll(path ref[string]) error {
	if len(*path) == 0 {
		return nil
	}
	if *path == "." || len(*path) >= 2 && (*path)[len(*path)-2:] == "/." {
		return pathErr("RemoveAll", path, int(errEINVAL))
	}
	e := removeErr(path)
	if e == 0 || e == int(errENOENT) {
		return nil
	}
	dir, serr := Lstat(path)
	if serr != nil {
		if IsNotExist(&serr) {
			return nil
		}
		return serr
	}
	if !dir.IsDir() {
		return pathErr("unlinkat", path, e)
	}
	entries, rerr := ReadDir(path)
	var first error
	if rerr != nil && !IsNotExist(&rerr) {
		first = rerr
	}
	for i := range entries {
		cname := entries[i].Name()
		child := joinPath(path, &cname)
		if err := RemoveAll(&child); err != nil && first == nil {
			first = err
		}
	}
	e = removeErr(path)
	if e == 0 || e == int(errENOENT) {
		return first
	}
	if first != nil {
		return first
	}
	return pathErr("unlinkat", path, e)
}

// A LinkError records an error during a link, symlink or rename and the
// paths involved.
type LinkError struct {
	Op  string
	Old string
	New string
	Err error
}

func (e ref[LinkError]) Error() string {
	return e.Op + " " + e.Old + " " + e.New + ": " + e.Err.Error()
}

func (e ref[LinkError]) Unwrap() ref[error] { return &e.Err }

// Rename moves oldpath to newpath, replacing newpath if it is a file.
func Rename(oldpath, newpath ref[string]) error {
	if r := sysRename(oldpath, newpath); r < 0 {
		en := new(Errno)
		*en = Errno(-r)
		return &LinkError{Op: "rename", Old: clone(*oldpath), New: clone(*newpath), Err: en}
	}
	return nil
}

// Chdir changes the current working directory.
func Chdir(dir ref[string]) error {
	if r := sysChdir(dir); r < 0 {
		return pathErr("chdir", dir, -r)
	}
	return nil
}

// Getwd returns the current working directory.
func Getwd() (string, error) {
	d := sysGetwd()
	if d == "" {
		return "", &SyscallError{Syscall: "getwd", Err: newErrno(errENOENT)}
	}
	return d, nil
}

// TempDir returns $TMPDIR, or /tmp.
func TempDir() string {
	d := Getenv(&"TMPDIR")
	if d == "" {
		return "/tmp"
	}
	return d
}

// UserHomeDir returns $HOME.
func UserHomeDir() (string, error) {
	d := Getenv(&"HOME")
	if d == "" {
		return "", errHomeUnset
	}
	return d, nil
}

var errHomeUnset = errors.New("$HOME is not defined")

var errPatternHasSeparator = errors.New("pattern contains path separator")

func newErrno(e Errno) error {
	p := new(Errno)
	*p = e
	return p
}

func prefixAndSuffix(pattern ref[string]) (string, string, bool) {
	for i := 0; i < len(*pattern); i++ {
		if (*pattern)[i] == '/' {
			return "", "", false
		}
	}
	for i := len(*pattern) - 1; i >= 0; i-- {
		if (*pattern)[i] == '*' {
			return (*pattern)[:i], (*pattern)[i+1:], true
		}
	}
	return clone(*pattern), "", true
}

// CreateTemp creates a new file in dir (TempDir if empty) named by
// pattern with its last "*" replaced by a random string, opened for
// reading and writing with mode 0600.
func CreateTemp(dir, pattern ref[string]) (*File, error) {
	d := clone(*dir)
	if d == "" {
		d = TempDir()
	}
	prefix, suffix, ok := prefixAndSuffix(pattern)
	if !ok {
		return nil, &PathError{Op: "createtemp", Path: clone(*pattern), Err: errPatternHasSeparator}
	}
	prefix = joinPath(&d, &prefix)
	for try := 0; try < 10000; try++ {
		name := prefix + itoa(int(sysRandom())) + suffix
		f, err := OpenFile(&name, O_RDWR|O_CREATE|O_EXCL, 0o600)
		if err != nil && IsExist(&err) {
			continue
		}
		return f, err
	}
	return nil, &PathError{Op: "createtemp", Path: prefix + "*" + suffix, Err: ErrExist}
}

// MkdirTemp creates a new directory in dir (TempDir if empty) named by
// pattern with its last "*" replaced by a random string, and returns its
// name.
func MkdirTemp(dir, pattern ref[string]) (string, error) {
	d := clone(*dir)
	if d == "" {
		d = TempDir()
	}
	prefix, suffix, ok := prefixAndSuffix(pattern)
	if !ok {
		return "", &PathError{Op: "mkdirtemp", Path: clone(*pattern), Err: errPatternHasSeparator}
	}
	prefix = joinPath(&d, &prefix)
	for try := 0; try < 10000; try++ {
		name := prefix + itoa(int(sysRandom())) + suffix
		r := sysMkdir(&name, 0o700)
		if r == 0 {
			return name, nil
		}
		if -r == int(errEEXIST) {
			continue
		}
		if -r == int(errENOENT) {
			if _, err := Stat(&d); IsNotExist(&err) {
				return "", pathErr("mkdirtemp", &d, -r)
			}
		}
		return "", pathErr("mkdirtemp", &name, -r)
	}
	return "", &PathError{Op: "mkdirtemp", Path: prefix + "*" + suffix, Err: ErrExist}
}

// A SyscallError records an error from a specific system call.
type SyscallError struct {
	Syscall string
	Err     error
}

func (e ref[SyscallError]) Error() string { return e.Syscall + ": " + e.Err.Error() }

func (e ref[SyscallError]) Unwrap() ref[error] { return &e.Err }

// Setenv sets the environment variable key to value (under the
// runtime's environment lock: safe with concurrent Getenv).
func Setenv(key, value ref[string]) error {
	if r := sysSetenv(key, value); r < 0 {
		return &SyscallError{Syscall: "setenv", Err: newErrno(Errno(-r))}
	}
	return nil
}

// Unsetenv unsets the environment variable key.
func Unsetenv(key ref[string]) error {
	if r := sysUnsetenv(key); r < 0 {
		return &SyscallError{Syscall: "unsetenv", Err: newErrno(Errno(-r))}
	}
	return nil
}

// Environ returns the environment as "key=value" strings.
func Environ() []string {
	b := sysEnviron()
	var out []string
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == 0 {
			out = append(out, string(b[start:i]))
			start = i + 1
		}
	}
	return out
}

// Getpid returns the process id.
func Getpid() int { return sysGetpid() }

// Hostname returns the host name reported by the kernel.
func Hostname() (string, error) {
	h := sysHostname()
	if h == "" {
		return "", &SyscallError{Syscall: "gethostname", Err: newErrno(errEINVAL)}
	}
	return h, nil
}

// Executable returns the path of the running executable.
func Executable() (string, error) {
	p := sysExecutable()
	if p == "" {
		return "", &PathError{Op: "readlink", Path: "/proc/self/exe", Err: newErrno(errENOENT)}
	}
	return p, nil
}

func (f ref[File]) checkOpen(op string) error {
	if f.h == 0 {
		return &PathError{Op: op, Path: clone(f.name), Err: ErrClosed}
	}
	return nil
}

// Seek sets the offset for the next Read or Write (whence: io.SeekStart,
// io.SeekCurrent, io.SeekEnd) and returns the new offset.
func (f ref[File]) Seek(offset int64, whence int) (int64, error) {
	if err := f.checkOpen("seek"); err != nil {
		return 0, err
	}
	r := sysSeek(f.h-1, offset, whence)
	if r < 0 {
		return 0, pathErr("seek", &f.name, int(-r))
	}
	return r, nil
}

// Sync commits the file's contents to stable storage.
func (f ref[File]) Sync() error {
	if err := f.checkOpen("sync"); err != nil {
		return err
	}
	if r := sysFsync(f.h - 1); r < 0 {
		return pathErr("sync", &f.name, -r)
	}
	return nil
}

// Truncate changes the size of the file.
func (f ref[File]) Truncate(size int64) error {
	if err := f.checkOpen("truncate"); err != nil {
		return err
	}
	if r := sysFtruncate(f.h-1, size); r < 0 {
		return pathErr("truncate", &f.name, -r)
	}
	return nil
}

// Truncate changes the size of the named file.
func Truncate(name ref[string], size int64) error {
	if r := sysTruncate(name, size); r < 0 {
		return pathErr("truncate", name, -r)
	}
	return nil
}

// Stat returns the FileInfo of the open file.
func (f ref[File]) Stat() (FileInfo, error) {
	if err := f.checkOpen("stat"); err != nil {
		return nil, err
	}
	b := sysFstat(f.h - 1)
	if e := le64(&b, 0); e != 0 {
		return nil, pathErr("stat", &f.name, int(e))
	}
	return statInfo(&b, basename(&f.name)), nil
}

var errNegativeOffset = errors.New("negative offset")

// ReadAt reads len(b) bytes at offset off; fewer only with an error
// (io.EOF at the end of the file).
func (f ref[File]) ReadAt(b mutview[byte], off int64) (int, error) {
	if err := f.checkOpen("read"); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, &PathError{Op: "readat", Path: clone(f.name), Err: errNegativeOffset}
	}
	n := 0
	for n < len(b) {
		m := sysPread(f.h-1, mut(b[n:]), off+int64(n))
		if m < 0 {
			return n, pathErr("read", &f.name, -m)
		}
		if m == 0 {
			return n, io.EOF
		}
		n += m
	}
	return n, nil
}

var errWriteAtInAppendMode = errors.New("os: invalid use of WriteAt on file opened with O_APPEND")

// WriteAt writes b at offset off.
func (f ref[File]) WriteAt(b view[byte], off int64) (int, error) {
	if err := f.checkOpen("write"); err != nil {
		return 0, err
	}
	if f.appendMode {
		return 0, errWriteAtInAppendMode
	}
	if off < 0 {
		return 0, &PathError{Op: "writeat", Path: clone(f.name), Err: errNegativeOffset}
	}
	n := sysPwrite(f.h-1, b, off)
	if n < 0 {
		return 0, pathErr("write", &f.name, -n)
	}
	return n, nil
}

// ReadDir reads the directory f in directory order: n > 0 returns at
// most n entries per call (io.EOF after the last), n <= 0 all the rest.
func (f mut[File]) ReadDir(n int) ([]DirEntry, error) {
	if f.h == 0 {
		return nil, &PathError{Op: "readdirent", Path: clone(f.name), Err: ErrClosed}
	}
	b := sysFReadDir(f.h - 1)
	all, e := dirEntries(&b, &f.name)
	if e != 0 {
		return nil, pathErr("readdirent", &f.name, e)
	}
	var out []DirEntry
	for i := range all {
		if i < f.dirpos {
			continue
		}
		if n > 0 && len(out) == n {
			break
		}
		out = append(out, take(all[i]))
	}
	f.dirpos += len(out)
	if n > 0 && len(out) == 0 {
		return out, io.EOF
	}
	return out, nil
}
