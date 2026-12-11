package os

// Files, directories, the environment and process information
// (docs/design/0036-files-processes.md decision 1), with Go's signatures
// under 0015's conventions: paths are ref[string], buffers views.

import (
	"errors"
	"io"
	"io/fs"
	"time"
)

// File mode bits (io/fs's values).
const (
	ModeDir        = fs.ModeDir
	ModeAppend     = fs.ModeAppend
	ModeExclusive  = fs.ModeExclusive
	ModeTemporary  = fs.ModeTemporary
	ModeSymlink    = fs.ModeSymlink
	ModeDevice     = fs.ModeDevice
	ModeNamedPipe  = fs.ModeNamedPipe
	ModeSocket     = fs.ModeSocket
	ModeSetuid     = fs.ModeSetuid
	ModeSetgid     = fs.ModeSetgid
	ModeCharDevice = fs.ModeCharDevice
	ModeSticky     = fs.ModeSticky
	ModeIrregular  = fs.ModeIrregular
	ModeType       = fs.ModeType
	ModePerm       = fs.ModePerm
)

// A FileInfo describes a file (io/fs's type).
type FileInfo = fs.FileInfo

// A DirEntry is an entry read from a directory (io/fs's type).
type DirEntry = fs.DirEntry

type fileStat struct {
	name    string
	size    int64
	mode    FileMode
	modTime time.Time
	dev     int64 // for SameFile
	ino     int64
}

func (fs *fileStat) Name() string       { return fs.name }
func (fs *fileStat) Size() int64        { return fs.size }
func (fs *fileStat) Mode() FileMode     { return fs.mode }
func (fs *fileStat) ModTime() time.Time { return fs.modTime }
func (fs *fileStat) IsDir() bool        { return fs.mode.IsDir() }

type dirEntry struct {
	dir  string
	name string
	typ  FileMode
}

func (d *dirEntry) Name() string   { return d.name }
func (d *dirEntry) IsDir() bool    { return d.typ.IsDir() }
func (d *dirEntry) Type() FileMode { return d.typ }
func (d *dirEntry) Info() (FileInfo, error) {
	p := joinPath(d.dir, d.name)
	return lstatNamed("lstat", p, d.name, false)
}

// String returns Go's form for printing a DirEntry ("d sub/", "- a.txt").
func (d *dirEntry) String() string {
	t := "-"
	if d.typ != 0 {
		t = d.typ.String()[:1]
	}
	s := t + " " + d.name
	if d.typ.IsDir() {
		s += "/"
	}
	return s
}

func le64(b []byte, i int) int64 {
	var v uint64
	for k := 7; k >= 0; k-- {
		v = v<<8 | uint64(b[i+k])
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
//
//gbc:param name=ref
func basename(name string) string {
	i := len(name) - 1
	for i > 0 && name[i] == '/' {
		i--
	}
	end := i + 1
	for i--; i >= 0; i-- {
		if name[i] == '/' {
			return name[i+1 : end]
		}
	}
	return name[:end]
}

//gbc:param name=own
func statInfo(b []byte, name string) FileInfo {
	return &fileStat{
		name:    name,
		size:    le64(b, 16),
		mode:    modeFromUnix(le64(b, 8)),
		modTime: time.Unix(le64(b, 24), le64(b, 32)),
		dev:     le64(b, 40),
		ino:     le64(b, 48),
	}
}

//gbc:param op=own path=ref name=ref
func lstatNamed(op string, path string, name string, follow bool) (FileInfo, error) {
	b := sysStat(path, follow)
	if e := le64(b, 0); e != 0 {
		return nil, pathErr(op, path, int(e))
	}
	return statInfo(b, name), nil
}

// Stat returns a FileInfo describing the named file (following links).
func Stat(name string) (FileInfo, error) {
	base := basename(name)
	return lstatNamed("stat", name, base, true)
}

// Lstat returns a FileInfo describing the named file; a symbolic link
// is described, not followed.
func Lstat(name string) (FileInfo, error) {
	base := basename(name)
	return lstatNamed("lstat", name, base, false)
}

//gbc:param dir=ref name=ref
func joinPath(dir, name string) string {
	if len(dir) > 0 && dir[len(dir)-1] == '/' {
		return dir + name
	}
	return dir + "/" + name
}

// dirEntries decodes sysReadDir's result: the entries and the errno.
//
//gbc:param dir=ref
func dirEntries(b []byte, dir string) ([]DirEntry, int) {
	if e := le64(b, 0); e != 0 {
		return nil, int(e)
	}
	var out []DirEntry
	i := 8
	for i < len(b) {
		t := b[i]
		j := i + 1
		for b[j] != 0 {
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
		out = append(out, &dirEntry{dir: dir, name: string(b[i+1 : j]), typ: typ})
		i = j + 1
	}
	return out, 0
}

//gbc:param es=mut
func sortEntries(es *[]DirEntry) {
	// insertion sort by name (directories are usually small)
	for i := 1; i < len(*es); i++ {
		for j := i; j > 0; j-- {
			a, b := (*es)[j-1].Name(), (*es)[j].Name()
			if a <= b {
				break
			}
			(*es)[j-1], (*es)[j] = (*es)[j], (*es)[j-1]
		}
	}
}

// ReadDir reads the named directory and returns its entries sorted by
// file name.
func ReadDir(name string) ([]DirEntry, error) {
	b := sysReadDir(name)
	es, e := dirEntries(b, name)
	if e != 0 {
		return nil, pathErr("open", name, e)
	}
	sortEntries(&es)
	return es, nil
}

// Mkdir creates a directory with the given permission bits (before umask).
func Mkdir(name string, perm FileMode) error {
	if r := sysMkdir(name, uint32(perm&ModePerm)); r < 0 {
		return pathErr("mkdir", name, -r)
	}
	return nil
}

// MkdirAll creates a directory and any missing parents; it does nothing
// if path is already a directory.
func MkdirAll(path string, perm FileMode) error {
	if dir, err := Stat(path); err == nil {
		if dir.IsDir() {
			return nil
		}
		return pathErr("mkdir", path, int(errENOTDIR))
	}
	i := len(path)
	for i > 0 && path[i-1] == '/' {
		i--
	}
	j := i
	for j > 0 && path[j-1] != '/' {
		j--
	}
	if j > 1 {
		parent := path[:j-1]
		if err := MkdirAll(parent, perm); err != nil {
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
func removeErr(name string) int {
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
func RemoveAll(path string) error {
	if len(path) == 0 {
		return nil
	}
	if path == "." || len(path) >= 2 && path[len(path)-2:] == "/." {
		return pathErr("RemoveAll", path, int(errEINVAL))
	}
	e := removeErr(path)
	if e == 0 || e == int(errENOENT) {
		return nil
	}
	dir, serr := Lstat(path)
	if serr != nil {
		if IsNotExist(serr) {
			return nil
		}
		return serr
	}
	if !dir.IsDir() {
		return pathErr("unlinkat", path, e)
	}
	entries, rerr := ReadDir(path)
	var first error
	if rerr != nil && !IsNotExist(rerr) {
		first = rerr
	}
	for i := range entries {
		cname := entries[i].Name()
		child := joinPath(path, cname)
		if err := RemoveAll(child); err != nil && first == nil {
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

func (e *LinkError) Error() string {
	return e.Op + " " + e.Old + " " + e.New + ": " + e.Err.Error()
}

func (e *LinkError) Unwrap() error { return e.Err }

// Rename moves oldpath to newpath, replacing newpath if it is a file.
func Rename(oldpath, newpath string) error {
	if r := sysRename(oldpath, newpath); r < 0 {
		en := new(Errno)
		*en = Errno(-r)
		return &LinkError{Op: "rename", Old: oldpath, New: newpath, Err: en}
	}
	return nil
}

// Chdir changes the current working directory.
func Chdir(dir string) error {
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
	d := Getenv("TMPDIR")
	if d == "" {
		return "/tmp"
	}
	return d
}

// UserHomeDir returns $HOME.
func UserHomeDir() (string, error) {
	d := Getenv("HOME")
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

//gbc:param pattern=ref
func prefixAndSuffix(pattern string) (string, string, bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '/' {
			return "", "", false
		}
	}
	for i := len(pattern) - 1; i >= 0; i-- {
		if pattern[i] == '*' {
			return pattern[:i], pattern[i+1:], true
		}
	}
	return pattern, "", true
}

// CreateTemp creates a new file in dir (TempDir if empty) named by
// pattern with its last "*" replaced by a random string, opened for
// reading and writing with mode 0600.
func CreateTemp(dir, pattern string) (*File, error) {
	d := dir
	if d == "" {
		d = TempDir()
	}
	prefix, suffix, ok := prefixAndSuffix(pattern)
	if !ok {
		return nil, &PathError{Op: "createtemp", Path: pattern, Err: errPatternHasSeparator}
	}
	prefix = joinPath(d, prefix)
	for try := 0; try < 10000; try++ {
		name := prefix + itoa(int(sysRandom())) + suffix
		f, err := OpenFile(name, O_RDWR|O_CREATE|O_EXCL, 0o600)
		if err != nil && IsExist(err) {
			continue
		}
		return f, err
	}
	return nil, &PathError{Op: "createtemp", Path: prefix + "*" + suffix, Err: ErrExist}
}

// MkdirTemp creates a new directory in dir (TempDir if empty) named by
// pattern with its last "*" replaced by a random string, and returns its
// name.
func MkdirTemp(dir, pattern string) (string, error) {
	d := dir
	if d == "" {
		d = TempDir()
	}
	prefix, suffix, ok := prefixAndSuffix(pattern)
	if !ok {
		return "", &PathError{Op: "mkdirtemp", Path: pattern, Err: errPatternHasSeparator}
	}
	prefix = joinPath(d, prefix)
	for try := 0; try < 10000; try++ {
		name := prefix + itoa(int(sysRandom())) + suffix
		r := sysMkdir(name, 0o700)
		if r == 0 {
			return name, nil
		}
		if -r == int(errEEXIST) {
			continue
		}
		if -r == int(errENOENT) {
			if _, err := Stat(d); IsNotExist(err) {
				return "", pathErr("mkdirtemp", d, -r)
			}
		}
		return "", pathErr("mkdirtemp", name, -r)
	}
	return "", &PathError{Op: "mkdirtemp", Path: prefix + "*" + suffix, Err: ErrExist}
}

// A SyscallError records an error from a specific system call.
type SyscallError struct {
	Syscall string
	Err     error
}

func (e *SyscallError) Error() string { return e.Syscall + ": " + e.Err.Error() }

func (e *SyscallError) Unwrap() error { return e.Err }

// Setenv sets the environment variable key to value (under the
// runtime's environment lock: safe with concurrent Getenv).
func Setenv(key, value string) error {
	if r := sysSetenv(key, value); r < 0 {
		return &SyscallError{Syscall: "setenv", Err: newErrno(Errno(-r))}
	}
	return nil
}

// Unsetenv unsets the environment variable key.
func Unsetenv(key string) error {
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

//gbc:param op=own
func (f *File) checkOpen(op string) error {
	if f.h == 0 {
		return &PathError{Op: op, Path: f.name, Err: ErrClosed}
	}
	return nil
}

// Seek sets the offset for the next Read or Write (whence: io.SeekStart,
// io.SeekCurrent, io.SeekEnd) and returns the new offset.
func (f *File) Seek(offset int64, whence int) (int64, error) {
	if err := f.checkOpen("seek"); err != nil {
		return 0, err
	}
	r := sysSeek(f.h-1, offset, whence)
	if r < 0 {
		return 0, pathErr("seek", f.name, int(-r))
	}
	return r, nil
}

// Sync commits the file's contents to stable storage.
func (f *File) Sync() error {
	if err := f.checkOpen("sync"); err != nil {
		return err
	}
	if r := sysFsync(f.h - 1); r < 0 {
		return pathErr("sync", f.name, -r)
	}
	return nil
}

// Truncate changes the size of the file.
func (f *File) Truncate(size int64) error {
	if err := f.checkOpen("truncate"); err != nil {
		return err
	}
	if r := sysFtruncate(f.h-1, size); r < 0 {
		return pathErr("truncate", f.name, -r)
	}
	return nil
}

// Truncate changes the size of the named file.
func Truncate(name string, size int64) error {
	if r := sysTruncate(name, size); r < 0 {
		return pathErr("truncate", name, -r)
	}
	return nil
}

// Stat returns the FileInfo of the open file.
func (f *File) Stat() (FileInfo, error) {
	if err := f.checkOpen("stat"); err != nil {
		return nil, err
	}
	b := sysFstat(f.h - 1)
	if e := le64(b, 0); e != 0 {
		return nil, pathErr("stat", f.name, int(e))
	}
	return statInfo(b, basename(f.name)), nil
}

var errNegativeOffset = errors.New("negative offset")

// ReadAt reads len(b) bytes at offset off; fewer only with an error
// (io.EOF at the end of the file).
func (f *File) ReadAt(b []byte, off int64) (int, error) {
	if err := f.checkOpen("read"); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, &PathError{Op: "readat", Path: f.name, Err: errNegativeOffset}
	}
	n := 0
	for n < len(b) {
		m := sysPread(f.h-1, b[n:], off+int64(n), f.direct)
		if m < 0 {
			return n, pathErr("read", f.name, -m)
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
func (f *File) WriteAt(b []byte, off int64) (int, error) {
	if err := f.checkOpen("write"); err != nil {
		return 0, err
	}
	if f.appendMode {
		return 0, errWriteAtInAppendMode
	}
	if off < 0 {
		return 0, &PathError{Op: "writeat", Path: f.name, Err: errNegativeOffset}
	}
	n := sysPwrite(f.h-1, b, off, f.direct)
	if n < 0 {
		return 0, pathErr("write", f.name, -n)
	}
	return n, nil
}

// ReadDir reads the directory f in directory order: n > 0 returns at
// most n entries per call (io.EOF after the last), n <= 0 all the rest.
func (f *File) ReadDir(n int) ([]DirEntry, error) {
	if f.h == 0 {
		return nil, &PathError{Op: "readdirent", Path: f.name, Err: ErrClosed}
	}
	b := sysFReadDir(f.h - 1)
	all, e := dirEntries(b, f.name)
	if e != 0 {
		return nil, pathErr("readdirent", f.name, e)
	}
	var out []DirEntry
	for i := range all {
		if i < f.dirpos {
			continue
		}
		if n > 0 && len(out) == n {
			break
		}
		//gbc:take
		out = append(out, all[i])
	}
	f.dirpos += len(out)
	if n > 0 && len(out) == 0 {
		return out, io.EOF
	}
	return out, nil
}
