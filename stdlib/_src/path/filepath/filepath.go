// Package filepath: GBC standard library (docs/design/0036-files-
// processes.md decision 2). File-system paths on Linux ('/'-separated),
// ported from Go; inputs are borrowed, results owned.
package filepath

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"sort"
)

const (
	Separator     = '/'
	ListSeparator = ':'
)

// ErrBadPattern indicates a pattern was malformed (path's value).
var ErrBadPattern = path.ErrBadPattern

// SkipDir and SkipAll are io/fs's values.
var (
	SkipDir = fs.SkipDir
	SkipAll = fs.SkipAll
)

// Clean returns the shortest equivalent path (see path.Clean).
func Clean(p ref[string]) string { return path.Clean(p) }

// Split splits p after its final separator.
func Split(p ref[string]) (dir, file string) { return path.Split(p) }

// Join joins the non-empty elements with separators and cleans the
// result.
func Join(elem ...string) string { return path.Join(elem...) }

// Ext returns the file name extension.
func Ext(p ref[string]) string { return path.Ext(p) }

// Base returns the last element of p.
func Base(p ref[string]) string { return path.Base(p) }

// Dir returns all but the last element of p, cleaned.
func Dir(p ref[string]) string { return path.Dir(p) }

// IsAbs reports whether p is absolute.
func IsAbs(p ref[string]) bool { return path.IsAbs(p) }

// Match reports whether name matches the shell pattern (see path.Match).
func Match(pattern, name ref[string]) (bool, error) { return path.Match(pattern, name) }

// ToSlash returns p with separators replaced by '/' (the same on Linux).
func ToSlash(p ref[string]) string { return clone(*p) }

// FromSlash returns p with '/' replaced by the separator (the same on
// Linux).
func FromSlash(p ref[string]) string { return clone(*p) }

// VolumeName returns the leading volume name ("" on Linux).
func VolumeName(p ref[string]) string { return "" }

// SplitList splits a PATH-style list at ListSeparator; "" gives an empty
// slice.
func SplitList(p ref[string]) []string {
	if *p == "" {
		return []string{}
	}
	var out []string
	start := 0
	for i := 0; i <= len(*p); i++ {
		if i == len(*p) || (*p)[i] == ListSeparator {
			out = append(out, (*p)[start:i])
			start = i + 1
		}
	}
	return out
}

// Abs returns an absolute form of p, joined to the working directory if
// it is relative.
func Abs(p ref[string]) (string, error) {
	if IsAbs(p) {
		return Clean(p), nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return Join(wd, clone(*p)), nil
}

// Rel returns a relative path that is lexically equivalent to targpath
// when joined to basepath, or an error if there is none.
func Rel(basepath, targpath ref[string]) (string, error) {
	base := Clean(basepath)
	targ := Clean(targpath)
	if targ == base {
		return ".", nil
	}
	if base == "." {
		base = ""
	}
	if targ == "." {
		targ = ""
	}
	baseSlashed := len(base) > 0 && base[0] == Separator
	targSlashed := len(targ) > 0 && targ[0] == Separator
	if baseSlashed != targSlashed {
		return "", errors.New("Rel: can't make " + *targpath + " relative to " + *basepath)
	}
	bl, tl := len(base), len(targ)
	var b0, bi, t0, ti int
	for {
		for bi < bl && base[bi] != Separator {
			bi++
		}
		for ti < tl && targ[ti] != Separator {
			ti++
		}
		if targ[t0:ti] != base[b0:bi] {
			break
		}
		if bi < bl {
			bi++
		}
		if ti < tl {
			ti++
		}
		b0, t0 = bi, ti
	}
	if base[b0:bi] == ".." {
		return "", errors.New("Rel: can't make " + *targpath + " relative to " + *basepath)
	}
	if b0 != bl {
		seps := 0
		for i := b0; i < bl; i++ {
			if base[i] == Separator {
				seps++
			}
		}
		buf := make([]byte, 0, 2+seps*3+1+tl-t0)
		buf = append(buf, '.', '.')
		for i := 0; i < seps; i++ {
			buf = append(buf, Separator, '.', '.')
		}
		if t0 != tl {
			buf = append(buf, Separator)
			for i := t0; i < tl; i++ {
				buf = append(buf, targ[i])
			}
		}
		return string(buf), nil
	}
	return targ[t0:], nil
}

func hasMeta(p ref[string]) bool {
	for i := 0; i < len(*p); i++ {
		switch (*p)[i] {
		case '*', '?', '[', '\\':
			return true
		}
	}
	return false
}

// cleanGlobPath prepares dir for a glob: "" is ".", a trailing separator
// is dropped (except for the root).
func cleanGlobPath(p ref[string]) string {
	switch *p {
	case "":
		return "."
	case "/":
		return "/"
	}
	return (*p)[:len(*p)-1]
}

// Glob returns the names of all files matching pattern, or nil; the only
// error is ErrBadPattern (I/O errors are ignored, as in Go).
func Glob(pattern ref[string]) (matches []string, err error) {
	return globDepth(pattern, 0)
}

func globDepth(pattern ref[string], depth int) ([]string, error) {
	if _, err := Match(pattern, &""); err != nil {
		return nil, err
	}
	if depth == 10000 {
		return nil, ErrBadPattern
	}
	if !hasMeta(pattern) {
		if _, err := os.Lstat(pattern); err != nil {
			return nil, nil
		}
		return []string{clone(*pattern)}, nil
	}
	dir, file := Split(pattern)
	dir = cleanGlobPath(&dir)
	if !hasMeta(&dir) {
		return glob(&dir, &file, nil)
	}
	if dir == *pattern {
		return nil, ErrBadPattern
	}
	m, err := globDepth(&dir, depth+1)
	if err != nil {
		return nil, err
	}
	var matches []string
	for i := range m {
		matches, err = glob(&m[i], &file, matches)
		if err != nil {
			return nil, err
		}
	}
	return matches, nil
}

// glob appends the entries of dir matching pattern (sorted) to matches.
func glob(dir, pattern ref[string], matches []string) ([]string, error) {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return matches, nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return matches, nil
	}
	es, _ := f.ReadDir(-1)
	var names []string
	for i := range es {
		names = append(names, es[i].Name())
	}
	sort.Strings(mut(names[:]))
	for i := range names {
		ok, err := Match(pattern, &names[i])
		if err != nil {
			return matches, err
		}
		if ok {
			matches = append(matches, Join(clone(*dir), clone(names[i])))
		}
	}
	return matches, nil
}

// again returns a fresh DirEntry for p, for WalkDir's second call to fn
// (the first took ownership of d): Go passes the same entry twice.
func again(p ref[string]) fs.DirEntry {
	info, err := os.Lstat(p)
	if err != nil {
		return nil
	}
	return fs.FileInfoToDirEntry(info)
}

func walkDir(p ref[string], d fs.DirEntry, fn func(path ref[string], d fs.DirEntry, err error) error) error {
	isDir := d.IsDir()
	if err := fn(p, d, nil); err != nil || !isDir {
		if err == SkipDir && isDir {
			err = nil
		}
		return err
	}
	dirs, err := os.ReadDir(p)
	if err != nil {
		// a second call, to report the ReadDir error
		err = fn(p, again(p), err)
		if err != nil {
			if err == SkipDir {
				err = nil
			}
			return err
		}
	}
	for i := range dirs {
		p1 := Join(clone(*p), dirs[i].Name())
		if err := walkDir(&p1, take(dirs[i]), fn); err != nil {
			if err == SkipDir {
				break
			}
			return err
		}
	}
	return nil
}

// WalkDir walks the file tree rooted at root in lexical order, calling
// fn (Go's fs.WalkDirFunc) for each file or directory, root included:
// returning SkipDir from a directory skips it (from a file, the rest of
// its directory), SkipAll ends the walk; a ReadDir error is reported by
// a second call for the directory. Symbolic links are not followed.
func WalkDir(root ref[string], fn func(path ref[string], d fs.DirEntry, err error) error) error {
	info, err := os.Lstat(root)
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = walkDir(root, fs.FileInfoToDirEntry(info), fn)
	}
	if err == SkipDir || err == SkipAll {
		return nil
	}
	return err
}
