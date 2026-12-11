package fs

import "path"

// A GlobFS is a file system with a Glob method.
type GlobFS interface {
	FS
	Glob(pattern ref[string]) ([]string, error)
}

// Glob returns the names of all files of fsys matching pattern, or nil
// if there is no matching file (Go's io/fs.Glob, M81 T2). The syntax of
// patterns is the same as in path.Match; the only possible error is
// path.ErrBadPattern (I/O errors are ignored). If fsys implements
// GlobFS, Glob calls fsys.Glob.
func Glob(fsys ref[FS], pattern ref[string]) (matches []string, err error) {
	return globWithLimit(fsys, pattern, 0)
}

func globWithLimit(fsys ref[FS], pattern ref[string], depth int) ([]string, error) {
	// This limit is added to prevent stack exhaustion issues (Go: CVE-2022-30630).
	if depth > 10000 {
		return nil, path.ErrBadPattern
	}
	if gfs, ok := fsys.(GlobFS); ok {
		return gfs.Glob(pattern)
	}
	// Check pattern is well-formed.
	if _, err := path.Match(pattern, &""); err != nil {
		return nil, err
	}
	if !hasMeta(pattern) {
		if _, err := Stat(fsys, pattern); err != nil {
			return nil, nil
		}
		return []string{clone(*pattern)}, nil
	}
	dir, file := path.Split(pattern)
	dir = cleanGlobPath(&dir)
	if !hasMeta(&dir) {
		return glob(fsys, &dir, &file, nil)
	}
	// Prevent infinite recursion (Go: issue 15879).
	if dir == *pattern {
		return nil, path.ErrBadPattern
	}
	m, err := globWithLimit(fsys, &dir, depth+1)
	if err != nil {
		return nil, err
	}
	var matches []string
	for i := range m {
		matches, err = glob(fsys, &m[i], &file, matches)
		if err != nil {
			return matches, err
		}
	}
	return matches, nil
}

// cleanGlobPath prepares path for glob matching: "" is ".", otherwise
// the trailing separator is chopped off.
func cleanGlobPath(p ref[string]) string {
	if *p == "" {
		return "."
	}
	return (*p)[0 : len(p)-1]
}

// glob searches for files matching pattern in the directory dir and
// appends them to matches; I/O errors are ignored.
func glob(fsys ref[FS], dir ref[string], pattern ref[string], matches []string) ([]string, error) {
	infos, err := ReadDir(fsys, dir)
	if err != nil {
		return matches, nil // ignore I/O error
	}
	for i := range infos {
		n := infos[i].Name()
		matched, err := path.Match(pattern, &n)
		if err != nil {
			return matches, err
		}
		if matched {
			matches = append(matches, path.Join(clone(*dir), n))
		}
	}
	return matches, nil
}

// hasMeta reports whether path contains any of the magic characters
// recognized by path.Match.
func hasMeta(p ref[string]) bool {
	for i := 0; i < len(p); i++ {
		switch (*p)[i] {
		case '*', '?', '[', '\\':
			return true
		}
	}
	return false
}
