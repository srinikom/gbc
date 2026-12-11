package os

// Modes, owners, times and links of named files, DirFS and CopyFS
// (docs/design/0078-os-net-http-slog-coverage.md decision 4, second
// half, M99 T5). Each system call is one narrow extern
// (extern_gbc.go) taking integers and borrowed paths.

import (
	"errors"
	"io"
	"io/fs"
	"sync"
	"time"
)

// Chmod changes the mode of the named file to mode (following a
// symbolic link): the permission bits, setuid, setgid and sticky.
func Chmod(name string, mode FileMode) error {
	if r := sysChmod(name, syscallMode(mode)); r < 0 {
		return pathErr("chmod", name, -r)
	}
	return nil
}

// Chown changes the numeric uid and gid of the named file (following a
// symbolic link); -1 keeps a value.
func Chown(name string, uid, gid int) error {
	if r := sysChown(name, uid, gid, true); r < 0 {
		return pathErr("chown", name, -r)
	}
	return nil
}

// Lchown changes the numeric uid and gid of the named file; a symbolic
// link itself is changed.
func Lchown(name string, uid, gid int) error {
	if r := sysChown(name, uid, gid, false); r < 0 {
		return pathErr("lchown", name, -r)
	}
	return nil
}

// Chtimes changes the access and modification times of the named file
// (following a symbolic link). A zero time.Time leaves that time
// unchanged.
func Chtimes(name string, atime time.Time, mtime time.Time) error {
	var an, mn int64
	if !atime.IsZero() {
		an = atime.UnixNano()
	}
	if !mtime.IsZero() {
		mn = mtime.UnixNano()
	}
	// Go's syscall.NsecToTimespec: seconds and a non-negative remainder
	asec, ansec := splitNsec(an)
	msec, mnsec := splitNsec(mn)
	if r := sysChtimes(name, asec, ansec, atime.IsZero(), msec, mnsec, mtime.IsZero()); r < 0 {
		return pathErr("chtimes", name, -r)
	}
	return nil
}

func splitNsec(n int64) (int64, int64) {
	sec := n / 1e9
	nsec := n % 1e9
	if nsec < 0 {
		nsec += 1e9
		sec--
	}
	return sec, nsec
}

// Link creates newname as a hard link to the oldname file.
func Link(oldname, newname string) error {
	if r := sysLink(oldname, newname, false); r < 0 {
		return &LinkError{Op: "link", Old: oldname, New: newname, Err: newErrno(Errno(-r))}
	}
	return nil
}

// Symlink creates newname as a symbolic link to oldname.
func Symlink(oldname, newname string) error {
	if r := sysLink(oldname, newname, true); r < 0 {
		return &LinkError{Op: "symlink", Old: oldname, New: newname, Err: newErrno(Errno(-r))}
	}
	return nil
}

// Readlink returns the destination of the named symbolic link, as
// stored (relative or absolute).
func Readlink(name string) (string, error) {
	b := sysReadlink(name)
	if e := le64(b, 0); e != 0 {
		return "", pathErr("readlink", name, int(e))
	}
	return string(b[8:]), nil
}

// DirFS returns a file system (an fs.FS) for the tree of files rooted
// at the directory dir; it holds a copy of dir. Names are checked with
// fs.ValidPath; symbolic links in the tree are followed, so the tree
// may lead outside dir, as in Go. The result implements fs.StatFS,
// fs.ReadFileFS, fs.ReadDirFS and fs.ReadLinkFS.
//
// GBC: Open returns the opened *File wrapped in a file whose Close and
// ReadDir take a shared receiver (fs.File's), so a type assertion of
// the result to *os.File fails where Go's succeeds.
func DirFS(dir string) fs.FS {
	return &dirFS{dir: dir}
}

type dirFS struct {
	dir string
}

var errEmptyRoot = errors.New("os: DirFS with empty root")

// join returns the path for name in the directory, or an error for an
// invalid name (ErrInvalid) or an empty root.
func (d *dirFS) join(name string) (string, error) {
	if d.dir == "" {
		return "", errEmptyRoot
	}
	if !fs.ValidPath(name) || containsNul(name) {
		return "", ErrInvalid
	}
	if d.dir[len(d.dir)-1] == '/' {
		return d.dir + name, nil
	}
	return d.dir + "/" + name, nil
}

func containsNul(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return true
		}
	}
	return false
}

// The methods below report the name they were given, not the joined
// path, in a *PathError, as Go's DirFS does (it rewrites the error's
// Path).

// Open opens the named file of the tree.
func (d *dirFS) Open(name string) (fs.File, error) {
	full, err := d.join(name)
	if err != nil {
		return nil, &PathError{Op: "open", Path: name, Err: err}
	}
	fd := sysOpen(full, O_RDONLY, 0)
	if fd < 0 {
		return nil, pathErr("open", name, -fd)
	}
	return &dirFile{f: &File{h: fd + 1, name: full, direct: sysRegular(fd)}}, nil
}

// ReadFile reads the named file of the tree.
func (d *dirFS) ReadFile(name string) ([]byte, error) {
	full, err := d.join(name)
	if err != nil {
		return nil, &PathError{Op: "readfile", Path: name, Err: err}
	}
	fd := sysOpen(full, O_RDONLY, 0)
	if fd < 0 {
		return nil, pathErr("open", name, -fd)
	}
	// named name, so that a read error names it
	f := &File{h: fd + 1, name: name, direct: sysRegular(fd)}
	return readAll(f)
}

// ReadDir reads the named directory of the tree, sorted by file name.
func (d *dirFS) ReadDir(name string) ([]DirEntry, error) {
	full, err := d.join(name)
	if err != nil {
		return nil, &PathError{Op: "readdir", Path: name, Err: err}
	}
	b := sysReadDir(full)
	es, e := dirEntries(b, full)
	if e != 0 {
		return nil, pathErr("open", name, e)
	}
	sortEntries(&es)
	return es, nil
}

// Stat describes the named file of the tree (following links).
func (d *dirFS) Stat(name string) (fs.FileInfo, error) {
	return d.stat("stat", name, true)
}

// Lstat describes the named file of the tree; a symbolic link is
// described, not followed.
func (d *dirFS) Lstat(name string) (fs.FileInfo, error) {
	return d.stat("lstat", name, false)
}

func (d *dirFS) stat(op string, name string, follow bool) (fs.FileInfo, error) {
	full, err := d.join(name)
	if err != nil {
		return nil, &PathError{Op: op, Path: name, Err: err}
	}
	b := sysStat(full, follow)
	if e := le64(b, 0); e != 0 {
		return nil, pathErr(op, name, int(e))
	}
	return statInfo(b, basename(full)), nil
}

// ReadLink returns the destination of the named symbolic link of the
// tree. An error names the joined path, as Go's does.
func (d *dirFS) ReadLink(name string) (string, error) {
	full, err := d.join(name)
	if err != nil {
		return "", &PathError{Op: "readlink", Path: name, Err: err}
	}
	return Readlink(full)
}

// dirFile is the fs.File DirFS's Open returns: the opened *File behind
// a lock, as fs.File's methods take a shared receiver and Close and
// ReadDir change the File.
type dirFile struct {
	mu sync.Mutex //gbc:guards f
	f  *File
}

func (d *dirFile) Stat() (fs.FileInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.Stat()
}

func (d *dirFile) Read(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.Read(p)
}

func (d *dirFile) ReadAt(p []byte, off int64) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.ReadAt(p, off)
}

func (d *dirFile) Seek(offset int64, whence int) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.Seek(offset, whence)
}

func (d *dirFile) ReadDir(n int) ([]DirEntry, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.ReadDir(n)
}

func (d *dirFile) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.f.Close()
}

// CopyFS copies the file system fsys into the directory dir, creating
// dir if necessary: directories with mode 0777, files with mode 0666
// plus the source's execute bits (before umask), symbolic links as
// symbolic links to the same target (fs.ReadLink). It does not
// overwrite existing files (an error that errors.Is ErrExist), follows
// symbolic links in dir, and stops at the first error.
func CopyFS(dir string, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if containsNul(path) || !fs.ValidPath(path) {
			return errInvalidPath
		}
		newPath := joinPath(dir, path)
		switch d.Type() {
		case ModeDir:
			return MkdirAll(newPath, 0o777)
		case ModeSymlink:
			target, err := fs.ReadLink(fsys, path)
			if err != nil {
				return err
			}
			return Symlink(target, newPath)
		case 0:
			return copyFSFile(fsys, path, newPath)
		}
		return &PathError{Op: "CopyFS", Path: path, Err: ErrInvalid}
	})
}

var errInvalidPath = errors.New("invalid path")

// copyFSFile copies the regular file path of fsys to newPath (CopyFS).
func copyFSFile(fsys fs.FS, path string, newPath string) error {
	r, err := fsys.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	info, err := r.Stat()
	if err != nil {
		return err
	}
	w, err := OpenFile(newPath, O_CREATE|O_EXCL|O_WRONLY, 0o666|info.Mode()&0o777)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return &PathError{Op: "Copy", Path: newPath, Err: err}
	}
	return w.Close()
}
