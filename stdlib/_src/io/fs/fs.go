// Package fs: GBC standard library (docs/design/0036-files-processes.md
// decision 2). The file-system interfaces and types shared by os,
// path/filepath and embed; os.FileMode, os.FileInfo, os.DirEntry and
// os.PathError name these types, as in Go.
package fs

import (
	"errors"
	"io"
	"time"
)

// Generic file-system errors (os's errors are the same values).
var (
	ErrInvalid    = errors.New("invalid argument")
	ErrPermission = errors.New("permission denied")
	ErrExist      = errors.New("file already exists")
	ErrNotExist   = errors.New("file does not exist")
	ErrClosed     = errors.New("file already closed")
)

// SkipDir, returned by a WalkDirFunc, skips the directory (or, for a
// file, the rest of its directory).
var SkipDir = errors.New("skip this directory")

// SkipAll, returned by a WalkDirFunc, ends the walk.
var SkipAll = errors.New("skip everything and stop the walk")

// A FileMode is a file's mode and permission bits (Go's values).
type FileMode uint32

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

	ModePerm FileMode = 0o777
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

// A FileInfo describes a file (Go's FileInfo without Sys).
type FileInfo interface {
	Name() string
	Size() int64
	Mode() FileMode
	ModTime() time.Time
	IsDir() bool
}

// A DirEntry is an entry read from a directory.
type DirEntry interface {
	Name() string
	IsDir() bool
	Type() FileMode
	Info() (FileInfo, error)
}

// PathError records an error and the operation and file path that
// caused it.
type PathError struct {
	Op   string
	Path string
	Err  error
}

func (e ref[PathError]) Error() string { return e.Op + " " + e.Path + ": " + e.Err.Error() }

// Unwrap returns the underlying error, for errors.Is and errors.As.
func (e ref[PathError]) Unwrap() ref[error] { return &e.Err }

// A File is an open file of an FS.
type File interface {
	Stat() (FileInfo, error)
	Read(p mutview[byte]) (int, error)
	Close() error
}

// A ReadDirFile is a directory file whose entries can be read with
// ReadDir: n > 0 returns at most n entries (io.EOF at the end), n <= 0
// all remaining ones. ReadDir takes a shared receiver, as Read does.
type ReadDirFile interface {
	File
	ReadDir(n int) ([]DirEntry, error)
}

// An FS provides access to a hierarchical file system; names are
// unrooted, slash-separated paths (ValidPath).
type FS interface {
	Open(name ref[string]) (File, error)
}

// A ReadFileFS reads whole files.
type ReadFileFS interface {
	FS
	ReadFile(name ref[string]) ([]byte, error)
}

// A ReadDirFS reads directories, sorted by file name.
type ReadDirFS interface {
	FS
	ReadDir(name ref[string]) ([]DirEntry, error)
}

// ValidPath reports whether name is a valid FS path: unrooted,
// slash-separated, with no empty, "." or ".." elements ("." alone names
// the root).
func ValidPath(name ref[string]) bool {
	if *name == "." {
		return true
	}
	start := 0
	for {
		i := start
		for i < len(*name) && (*name)[i] != '/' {
			i++
		}
		elem := (*name)[start:i]
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
		if i == len(*name) {
			return true
		}
		start = i + 1
	}
}

// ReadFile reads the named file of fsys (its ReadFile method if it is
// a ReadFileFS).
func ReadFile(fsys ref[FS], name ref[string]) ([]byte, error) {
	if rf, ok := fsys.(ReadFileFS); ok {
		return rf.ReadFile(name)
	}
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	var data []byte
	var buf [512]byte
	for {
		n, err := file.Read(mut(buf[:]))
		data = append(data, buf[:n]...)
		if err != nil {
			file.Close()
			if err == io.EOF {
				return data, nil
			}
			return data, err
		}
	}
}

// ReadDir reads the named directory of fsys, sorted by file name: with
// its ReadDir method if it is a ReadDirFS, else by opening the directory
// as a ReadDirFile.
func ReadDir(fsys ref[FS], name ref[string]) ([]DirEntry, error) {
	if rd, ok := fsys.(ReadDirFS); ok {
		return rd.ReadDir(name)
	}
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	dir, ok := file.(ReadDirFile)
	if !ok {
		file.Close()
		return nil, &PathError{Op: "readdir", Path: clone(*name), Err: errors.New("not implemented")}
	}
	list, err := dir.ReadDir(-1)
	file.Close()
	// insertion sort by name (stable)
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j-1].Name() > list[j].Name(); j-- {
			list[j-1], list[j] = take(list[j]), take(list[j-1])
		}
	}
	return list, err
}

// A StatFS is a file system with a Stat method.
type StatFS interface {
	FS
	Stat(name ref[string]) (FileInfo, error)
}

// A ReadLinkFS is a file system that supports symbolic links (Go 1.25,
// M99 T5): ReadLink returns a link's destination and Lstat describes a
// link without following it; errors should be *PathErrors.
type ReadLinkFS interface {
	FS
	ReadLink(name ref[string]) (string, error)
	Lstat(name ref[string]) (FileInfo, error)
}

// ReadLink returns the destination of the named symbolic link of fsys;
// a PathError with ErrInvalid if fsys is not a ReadLinkFS.
func ReadLink(fsys ref[FS], name ref[string]) (string, error) {
	sym, ok := fsys.(ReadLinkFS)
	if !ok {
		return "", &PathError{Op: "readlink", Path: clone(*name), Err: ErrInvalid}
	}
	return sym.ReadLink(name)
}

// Lstat describes the named file of fsys without following a symbolic
// link if fsys is a ReadLinkFS, and is Stat otherwise.
func Lstat(fsys ref[FS], name ref[string]) (FileInfo, error) {
	sym, ok := fsys.(ReadLinkFS)
	if !ok {
		return Stat(fsys, name)
	}
	return sym.Lstat(name)
}

// Stat returns a FileInfo describing the named file of fsys (its Stat
// method if it is a StatFS).
func Stat(fsys ref[FS], name ref[string]) (FileInfo, error) {
	if sfs, ok := fsys.(StatFS); ok {
		return sfs.Stat(name)
	}
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	file.Close()
	return info, err
}

type statDirEntry struct {
	info FileInfo
}

func (d ref[statDirEntry]) Name() string   { return d.info.Name() }
func (d ref[statDirEntry]) IsDir() bool    { return d.info.IsDir() }
func (d ref[statDirEntry]) Type() FileMode { return d.info.Mode().Type() }
func (d ref[statDirEntry]) Info() (FileInfo, error) {
	return &infoCopy{name: d.info.Name(), size: d.info.Size(), mode: d.info.Mode(), modTime: d.info.ModTime()}, nil
}

// infoCopy is a copy of a FileInfo's results (FileInfo values are not
// cloneable).
type infoCopy struct {
	name    string
	size    int64
	mode    FileMode
	modTime time.Time
}

func (fi ref[infoCopy]) Name() string       { return clone(fi.name) }
func (fi ref[infoCopy]) Size() int64        { return fi.size }
func (fi ref[infoCopy]) Mode() FileMode     { return fi.mode }
func (fi ref[infoCopy]) ModTime() time.Time { return fi.modTime }
func (fi ref[infoCopy]) IsDir() bool        { return fi.mode.IsDir() }

// FileInfoToDirEntry returns a DirEntry with the information of info.
func FileInfoToDirEntry(info FileInfo) DirEntry {
	if info == nil {
		return nil
	}
	return &statDirEntry{info: info}
}

// FormatDirEntry returns Go's printing form of dir ("d sub/", "- a").
func FormatDirEntry(dir ref[DirEntry]) string {
	mode := dir.Type().String()
	s := mode[:len(mode)-9] + " " + dir.Name()
	if dir.IsDir() {
		s += "/"
	}
	return s
}

// FormatFileInfo returns Go's printing form of info
// ("-rw-r--r-- 5 2024-01-02 03:04:05 name").
func FormatFileInfo(info ref[FileInfo]) string {
	s := info.Mode().String() + " " + itoa64(info.Size()) + " " + info.ModTime().Format(&"2006-01-02 15:04:05") + " " + info.Name()
	if info.IsDir() {
		s += "/"
	}
	return s
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	var b [20]byte
	i := len(b)
	for n != 0 {
		d := n % 10
		if d < 0 {
			d = -d
		}
		i--
		b[i] = byte('0' + d)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func join(dir, name ref[string]) string {
	if *dir == "." {
		return clone(*name)
	}
	return *dir + "/" + *name
}

func walkDir(fsys ref[FS], name ref[string], d DirEntry, fn func(path ref[string], d DirEntry, err error) error) error {
	isDir := d.IsDir()
	if err := fn(name, d, nil); err != nil || !isDir {
		if err == SkipDir && isDir {
			err = nil
		}
		return err
	}
	dirs, err := ReadDir(fsys, name)
	if err != nil {
		// second call, to report the ReadDir error (fn owned the
		// first entry: give it a fresh one, as Go passes d again)
		var d2 DirEntry
		if info, serr := Stat(fsys, name); serr == nil {
			d2 = FileInfoToDirEntry(info)
		}
		err = fn(name, d2, err)
		if err != nil {
			if err == SkipDir && isDir {
				err = nil
			}
			return err
		}
	}
	for i := range dirs {
		cname := dirs[i].Name()
		p := join(name, &cname)
		if err := walkDir(fsys, &p, take(dirs[i]), fn); err != nil {
			if err == SkipDir {
				break
			}
			return err
		}
	}
	return nil
}

// WalkDir walks the tree of fsys rooted at root in lexical order,
// calling fn for each file or directory (see path/filepath.WalkDir). fn
// is Go's WalkDirFunc; it borrows the path (0004). (GBC has no named
// function types, so WalkDirFunc is not declared.)
func WalkDir(fsys ref[FS], root ref[string], fn func(path ref[string], d DirEntry, err error) error) error {
	info, err := Stat(fsys, root)
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = walkDir(fsys, root, FileInfoToDirEntry(info), fn)
	}
	if err == SkipDir || err == SkipAll {
		return nil
	}
	return err
}
