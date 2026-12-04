// Package fstest: GBC standard library (docs/design/0014-stdlib.md).
// MapFS, an in-memory file system, and TestFS, a checker of fs.FS
// implementations, with Go's behaviour.
//
// MapFS's methods borrow the map; the files and infos they return are
// copies (an fs.File is an owned value and cannot borrow the map).
// MapFile has no Sys field and symbolic links are not followed (Mode
// bits are reported, Data is read as file content); MapFS has no Sub,
// Glob, ReadLink or Lstat (GBC's io/fs has no SubFS, GlobFS or
// ReadLinkFS).
package fstest

import (
	"errors"
	"io"
	"io/fs"
	"time"
)

// A MapFS is a simple in-memory file system for use in tests: a map
// from path names (arguments to Open) to information about the files
// or directories they represent. Parent directories that are not in
// the map are synthesized.
type MapFS map[string]*MapFile

// A MapFile describes a single file in a MapFS.
type MapFile struct {
	Data    []byte      // file content
	Mode    fs.FileMode // fs.FileInfo.Mode
	ModTime time.Time   // fs.FileInfo.ModTime
}

// mapFileInfo is a FileInfo and a DirEntry: a copy of a MapFile's
// attributes.
type mapFileInfo struct {
	name    string
	size    int64
	mode    fs.FileMode
	modTime time.Time
}

func newInfo(name string, f ref[*MapFile]) mapFileInfo {
	return mapFileInfo{name: name, size: int64(len(f.Data)), mode: f.Mode, modTime: clone(f.ModTime)}
}

func dirInfo(name string) mapFileInfo {
	return mapFileInfo{name: name, mode: fs.ModeDir | 0o555}
}

// Name is path.Base of the name: "" (a child of "a" in a map with the
// key "a//b") is ".".
func (i ref[mapFileInfo]) Name() string {
	if i.name == "" {
		return "."
	}
	return clone(i.name)
}

func (i ref[mapFileInfo]) Size() int64                { return i.size }
func (i ref[mapFileInfo]) Mode() fs.FileMode          { return i.mode }
func (i ref[mapFileInfo]) Type() fs.FileMode          { return i.mode.Type() }
func (i ref[mapFileInfo]) ModTime() time.Time         { return clone(i.modTime) }
func (i ref[mapFileInfo]) IsDir() bool                { return i.mode&fs.ModeDir != 0 }
func (i ref[mapFileInfo]) Info() (fs.FileInfo, error) { return i.boxed(), nil }

func (i ref[mapFileInfo]) boxed() *mapFileInfo {
	p := new(mapFileInfo)
	*p = clone(*i)
	return p
}

// String returns fs.FormatFileInfo's form.
func (i ref[mapFileInfo]) String() string {
	var fi fs.FileInfo = i.boxed()
	return fs.FormatFileInfo(&fi)
}

// base returns the last element of a valid path ("." for ".").
func base(name ref[string]) string {
	i := len(*name) - 1
	for i >= 0 && (*name)[i] != '/' {
		i--
	}
	return (*name)[i+1:]
}

func hasPrefix(s, prefix ref[string]) bool {
	return len(*s) >= len(*prefix) && (*s)[:len(*prefix)] == *prefix
}

func indexSlash(s ref[string]) int {
	for i := 0; i < len(*s); i++ {
		if (*s)[i] == '/' {
			return i
		}
	}
	return -1
}

func notExist(op ref[string], name ref[string]) error {
	return &fs.PathError{Op: clone(*op), Path: clone(*name), Err: fs.ErrNotExist}
}

// Open opens the named file or directory. A directory lists the files
// of the map below it and the synthesized subdirectories, sorted.
func (fsys ref[MapFS]) Open(name ref[string]) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, notExist(&"open", name)
	}
	file, ok := &(*fsys)[*name]
	if ok && *file != nil && (*file).Mode&fs.ModeDir == 0 {
		return &openMapFile{path: clone(*name), info: newInfo(base(name), file), data: clone((*file).Data)}, nil
	}
	var list []mapFileInfo
	var need []string // synthesized directories, without duplicates
	prefix := ""
	if *name != "." {
		prefix = *name + "/"
	}
	for fname, f := range *fsys {
		if *name != "." && !hasPrefix(fname, &prefix) {
			continue
		}
		felem := (*fname)[len(prefix):]
		i := indexSlash(&felem)
		if i < 0 {
			if *name != "." || felem != "." {
				if *f == nil {
					list = append(list, mapFileInfo{name: felem})
				} else {
					list = append(list, newInfo(felem, f))
				}
			}
			continue
		}
		dir := felem[:i]
		seen := false
		for k := range need {
			if need[k] == dir {
				seen = true
				break
			}
		}
		if !seen {
			need = append(need, dir)
		}
	}
	if *name != "." && !(ok && *file != nil) && len(list) == 0 && len(need) == 0 {
		return nil, notExist(&"open", name)
	}
	for k := range need {
		listed := false
		for j := range list {
			if list[j].name == need[k] {
				listed = true
				break
			}
		}
		if !listed {
			list = append(list, dirInfo(take(need[k])))
		}
	}
	// insertion sort by name
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j-1].name > list[j].name; j-- {
			list[j-1], list[j] = take(list[j]), take(list[j-1])
		}
	}
	var info mapFileInfo
	if ok && *file != nil {
		info = newInfo(base(name), file)
	} else {
		info = dirInfo(base(name))
	}
	return &mapDir{path: clone(*name), info: info, entry: list}, nil
}

// ReadFile reads the named file, as fs.ReadFile does through Open.
func (fsys ref[MapFS]) ReadFile(name ref[string]) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	var data []byte
	var buf [512]byte
	for {
		n, err := f.Read(mut(buf[:]))
		data = append(data, buf[:n]...)
		if err != nil {
			f.Close()
			if err == io.EOF {
				return data, nil
			}
			return data, err
		}
	}
}

// Stat returns a FileInfo describing the named file, as fs.Stat does.
func (fsys ref[MapFS]) Stat(name ref[string]) (fs.FileInfo, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	f.Close()
	return info, err
}

// ReadDir reads the named directory, sorted by name, as fs.ReadDir
// does through Open (a file gives "readdir name: not implemented").
func (fsys ref[MapFS]) ReadDir(name ref[string]) ([]fs.DirEntry, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	d, ok := f.(fs.ReadDirFile)
	if !ok {
		f.Close()
		return nil, &fs.PathError{Op: "readdir", Path: clone(*name), Err: errors.New("not implemented")}
	}
	list, err := d.ReadDir(-1)
	f.Close()
	return list, err
}

// openMapFile is an open regular file: a copy of its data.
type openMapFile struct {
	path   string
	info   mapFileInfo
	data   []byte
	offset mutex[int64] // Read takes a shared receiver; fs.File values must be Sync
}

func (f ref[openMapFile]) Stat() (fs.FileInfo, error) { return f.info.boxed(), nil }

func (f ref[openMapFile]) Close() error { return nil }

func (f ref[openMapFile]) Read(b mutview[byte]) (int, error) {
	g := f.offset.Lock()
	off := *g
	if off >= int64(len(f.data)) {
		return 0, io.EOF
	}
	if off < 0 {
		return 0, &fs.PathError{Op: "read", Path: clone(f.path), Err: fs.ErrInvalid}
	}
	n := 0
	for n < len(b) && int(off)+n < len(f.data) {
		b[n] = f.data[int(off)+n]
		n++
	}
	*g = off + int64(n)
	return n, nil
}

// mapDir is an open directory: a sorted copy of its entries.
type mapDir struct {
	path   string
	info   mapFileInfo
	entry  []mapFileInfo
	offset mutex[int]
}

func (d ref[mapDir]) Stat() (fs.FileInfo, error) { return d.info.boxed(), nil }

func (d ref[mapDir]) Close() error { return nil }

func (d ref[mapDir]) Read(b mutview[byte]) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: clone(d.path), Err: fs.ErrInvalid}
}

// ReadDir returns the next count entries (all remaining ones if
// count <= 0), and io.EOF at the end when count > 0.
func (d ref[mapDir]) ReadDir(count int) ([]fs.DirEntry, error) {
	g := d.offset.Lock()
	n := len(d.entry) - *g
	if n == 0 && count > 0 {
		return nil, io.EOF
	}
	if count > 0 && n > count {
		n = count
	}
	list := make([]fs.DirEntry, 0, n)
	for i := 0; i < n; i++ {
		list = append(list, d.entry[*g+i].boxed())
	}
	*g += n
	return list, nil
}
