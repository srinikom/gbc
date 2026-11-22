// Package embed: GBC standard library (docs/design/0036-files-processes.md
// decision 3). The compiler fills an FS variable marked //go:embed with
// the matched files (internal/frontend/embed.go calls newFS); an FS is
// read-only and implements io/fs's FS, ReadFileFS and ReadDirFS. Opening
// a file copies its contents (Go's FS does not copy).
package embed

import (
	"errors"
	"io"
	"io/fs"
	"time"
)

// An FS is a read-only collection of files embedded at build time; the
// zero FS is empty.
type FS struct {
	files []file
}

// A file is a file or (name ending in "/") directory of an FS.
type file struct {
	name string
	data string
}

// newFS builds the FS of a //go:embed variable: names are slash paths,
// directories end in "/" (only called by compiler-generated code).
func newFS(names []string, data []string) FS {
	var fsys FS
	for i := range names {
		fsys.files = append(fsys.files, file{name: take(names[i]), data: take(data[i])})
	}
	return fsys
}

func (f ref[file]) isDir() bool { return len(f.name) > 0 && f.name[len(f.name)-1] == '/' }

// split returns the directory ("." at the top) and the base name.
func (f ref[file]) split() (string, string) {
	n := len(f.name)
	if f.isDir() {
		n--
	}
	i := n - 1
	for i >= 0 && f.name[i] != '/' {
		i--
	}
	if i < 0 {
		return ".", f.name[:n]
	}
	return f.name[:i], f.name[i+1 : n]
}

func (f ref[file]) info() fs.FileInfo {
	_, base := f.split()
	mode := fs.FileMode(0o444)
	if f.isDir() {
		mode = fs.ModeDir | 0o555
	}
	return &fileInfo{name: base, size: int64(len(f.data)), mode: mode}
}

type fileInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func (fi ref[fileInfo]) Name() string       { return clone(fi.name) }
func (fi ref[fileInfo]) Size() int64        { return fi.size }
func (fi ref[fileInfo]) Mode() fs.FileMode  { return fi.mode }
func (fi ref[fileInfo]) ModTime() time.Time { return time.Time{} }
func (fi ref[fileInfo]) IsDir() bool        { return fi.mode.IsDir() }

type dirEntry struct {
	name string
	size int64
	mode fs.FileMode
}

func (d ref[dirEntry]) Name() string      { return clone(d.name) }
func (d ref[dirEntry]) IsDir() bool       { return d.mode.IsDir() }
func (d ref[dirEntry]) Type() fs.FileMode { return d.mode.Type() }
func (d ref[dirEntry]) Info() (fs.FileInfo, error) {
	return &fileInfo{name: clone(d.name), size: d.size, mode: d.mode}, nil
}

// lookup returns the index of the named file or directory, -1 if none;
// "." is the root (-2).
func (f ref[FS]) lookup(name ref[string]) int {
	if *name == "." {
		return -2
	}
	for i := range f.files {
		fl := &f.files[i]
		if fl.name == *name || fl.isDir() && len(fl.name) == len(*name)+1 && fl.name[:len(*name)] == *name {
			return i
		}
	}
	return -1
}

var errNotDir = errors.New("not a directory")
var errIsDir = errors.New("is a directory")

// Open opens the named file (a directory opens as a file whose Read
// fails).
func (f ref[FS]) Open(name ref[string]) (fs.File, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	switch {
	case i == -1:
		return nil, &fs.PathError{Op: "open", Path: clone(*name), Err: fs.ErrNotExist}
	case i == -2:
		return &openFile{name: "./", dir: true, info: &fileInfo{name: ".", mode: fs.ModeDir | 0o555}}, nil
	}
	// a directory keeps its internal name ("d/"), as Go reports it
	fl := &f.files[i]
	return &openFile{name: clone(fl.name), data: clone(fl.data), dir: fl.isDir(), info: fl.info()}, nil
}

type openFile struct {
	name   string
	data   string
	dir    bool
	info   fs.FileInfo
	offset mutex[int] // Read takes a shared receiver; fs.File values must be Sync
}

func (o ref[openFile]) Stat() (fs.FileInfo, error) {
	return &fileInfo{name: o.info.Name(), size: o.info.Size(), mode: o.info.Mode()}, nil
}

func (o ref[openFile]) Read(p mutview[byte]) (int, error) {
	if o.dir {
		return 0, &fs.PathError{Op: "read", Path: clone(o.name), Err: errIsDir}
	}
	g := o.offset.Lock()
	off := *g
	if off >= len(o.data) {
		g.Unlock()
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off+n < len(o.data) {
		p[n] = o.data[off+n]
		n++
	}
	*g = off + n
	g.Unlock()
	return n, nil
}

func (o ref[openFile]) Close() error { return nil }

// ReadFile returns a copy of the named file's contents.
func (f ref[FS]) ReadFile(name ref[string]) ([]byte, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	if i == -1 {
		return nil, &fs.PathError{Op: "open", Path: clone(*name), Err: fs.ErrNotExist}
	}
	if i == -2 || f.files[i].isDir() {
		return nil, &fs.PathError{Op: "read", Path: clone(*name), Err: errIsDir}
	}
	return []byte(f.files[i].data), nil
}

// ReadDir returns the entries of the named directory, sorted by name.
func (f ref[FS]) ReadDir(name ref[string]) ([]fs.DirEntry, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	if i == -1 {
		return nil, &fs.PathError{Op: "open", Path: clone(*name), Err: fs.ErrNotExist}
	}
	if i >= 0 && !f.files[i].isDir() {
		return nil, &fs.PathError{Op: "read", Path: clone(*name), Err: errNotDir}
	}
	var out []fs.DirEntry
	var names []string
	for k := range f.files {
		fl := &f.files[k]
		dir, base := fl.split()
		if dir != *name {
			continue
		}
		mode := fs.FileMode(0o444)
		if fl.isDir() {
			mode = fs.ModeDir | 0o555
		}
		// insertion by name
		j := len(names)
		names = append(names, clone(base))
		out = append(out, &dirEntry{name: base, size: int64(len(fl.data)), mode: mode})
		for j > 0 && names[j-1] > names[j] {
			names[j-1], names[j] = take(names[j]), take(names[j-1])
			out[j-1], out[j] = take(out[j]), take(out[j-1])
			j--
		}
	}
	return out, nil
}
