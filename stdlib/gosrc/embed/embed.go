// Package embed: GBC standard library (docs/design/0036-files-processes.md
// decision 3). The compiler fills an FS variable marked //go:embed with
// the matched files (internal/frontend/embed.go calls newFS); an FS is
// read-only and implements io/fs's FS, ReadFileFS and ReadDirFS. Opening
// a file copies its contents (Go's FS does not copy).
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T4); newFS,
// which moves the embedded strings in, is GBC (newfs_gbc.go).
package embed

import (
	"errors"
	"io"
	"io/fs"
	"sync"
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

func (f *file) isDir() bool { return len(f.name) > 0 && f.name[len(f.name)-1] == '/' }

// split returns the directory ("." at the top) and the base name.
func (f *file) split() (string, string) {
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

func (f *file) info() fs.FileInfo {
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

func (fi *fileInfo) Name() string       { return fi.name }
func (fi *fileInfo) Size() int64        { return fi.size }
func (fi *fileInfo) Mode() fs.FileMode  { return fi.mode }
func (fi *fileInfo) ModTime() time.Time { return time.Time{} }
func (fi *fileInfo) IsDir() bool        { return fi.mode.IsDir() }

type dirEntry struct {
	name string
	size int64
	mode fs.FileMode
}

func (d *dirEntry) Name() string      { return d.name }
func (d *dirEntry) IsDir() bool       { return d.mode.IsDir() }
func (d *dirEntry) Type() fs.FileMode { return d.mode.Type() }
func (d *dirEntry) Info() (fs.FileInfo, error) {
	return &fileInfo{name: d.name, size: d.size, mode: d.mode}, nil
}

// lookup returns the index of the named file or directory, -1 if none;
// "." is the root (-2).
func (f *FS) lookup(name string) int {
	if name == "." {
		return -2
	}
	for i := range f.files {
		fl := &f.files[i]
		if fl.name == name || fl.isDir() && len(fl.name) == len(name)+1 && fl.name[:len(name)] == name {
			return i
		}
	}
	return -1
}

var errNotDir = errors.New("not a directory")
var errIsDir = errors.New("is a directory")

// Open opens the named file (a directory opens as a file whose Read
// fails).
func (f *FS) Open(name string) (fs.File, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	switch {
	case i == -1:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	case i == -2:
		return &openFile{name: "./", dir: true, info: &fileInfo{name: ".", mode: fs.ModeDir | 0o555}}, nil
	}
	// a directory keeps its internal name ("d/"), as Go reports it
	fl := &f.files[i]
	return &openFile{name: fl.name, data: fl.data, dir: fl.isDir(), info: fl.info()}, nil
}

type openFile struct {
	name   string
	data   string
	dir    bool
	info   fs.FileInfo
	mu     sync.Mutex //gbc:guards offset
	offset int        // Read takes a shared receiver; fs.File values must be Sync
}

func (o *openFile) Stat() (fs.FileInfo, error) {
	return &fileInfo{name: o.info.Name(), size: o.info.Size(), mode: o.info.Mode()}, nil
}

func (o *openFile) Read(p []byte) (int, error) {
	if o.dir {
		return 0, &fs.PathError{Op: "read", Path: o.name, Err: errIsDir}
	}
	o.mu.Lock()
	off := o.offset
	if off >= len(o.data) {
		o.mu.Unlock()
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off+n < len(o.data) {
		p[n] = o.data[off+n]
		n++
	}
	o.offset = off + n
	o.mu.Unlock()
	return n, nil
}

func (o *openFile) Close() error { return nil }

// ReadFile returns a copy of the named file's contents.
func (f *FS) ReadFile(name string) ([]byte, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	if i == -1 {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if i == -2 || f.files[i].isDir() {
		return nil, &fs.PathError{Op: "read", Path: name, Err: errIsDir}
	}
	return []byte(f.files[i].data), nil
}

// ReadDir returns the entries of the named directory, sorted by name.
func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	i := -1
	if fs.ValidPath(name) {
		i = f.lookup(name)
	}
	if i == -1 {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if i >= 0 && !f.files[i].isDir() {
		return nil, &fs.PathError{Op: "read", Path: name, Err: errNotDir}
	}
	var out []fs.DirEntry
	var names []string
	for k := range f.files {
		fl := &f.files[k]
		dir, base := fl.split()
		if dir != name {
			continue
		}
		mode := fs.FileMode(0o444)
		if fl.isDir() {
			mode = fs.ModeDir | 0o555
		}
		// insertion by name
		j := len(names)
		names = append(names, base)
		out = append(out, &dirEntry{name: base, size: int64(len(fl.data)), mode: mode})
		for j > 0 && names[j-1] > names[j] {
			names[j-1], names[j] = names[j], names[j-1]
			out[j-1], out[j] = out[j], out[j-1]
			j--
		}
	}
	return out, nil
}
