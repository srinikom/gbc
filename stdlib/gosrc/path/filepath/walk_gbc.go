//go:build gbc

package filepath

import (
	"io/fs"
	"os"
)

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

func walk(p ref[string], info fs.FileInfo, fn func(path ref[string], info fs.FileInfo, err error) error) error {
	if !info.IsDir() {
		return fn(p, info, nil)
	}
	names, err := readDirNames(p)
	failed := err != nil
	err1 := fn(p, info, err)
	// a ReadDir error is reported to fn with the directory's info; then
	// the directory is skipped, as in Go
	if failed || err1 != nil {
		return err1
	}
	for i := range names {
		name := Join(clone(*p), take(names[i]))
		fi, err := os.Lstat(&name)
		if err != nil {
			if err := fn(&name, nil, err); err != nil && err != SkipDir {
				return err
			}
		} else {
			isDir := fi.IsDir()
			err = walk(&name, fi, fn)
			if err != nil {
				if !isDir || err != SkipDir {
					return err
				}
			}
		}
	}
	return nil
}

// readDirNames returns the sorted names of the entries of dir.
func readDirNames(dir ref[string]) ([]string, error) {
	ents, err := os.ReadDir(dir)
	var names []string
	for i := range ents {
		names = append(names, ents[i].Name())
	}
	return names, err
}

// Walk walks the file tree rooted at root in lexical order, calling fn
// for each file or directory, root included (Go's filepath.Walk; fn is
// Go's WalkFunc, whose info is nil when err reports that the root could
// not be read; the WalkFunc type name is not provided): it
// lstats every entry (WalkDir is more efficient); returning SkipDir
// from a directory skips it (from a file, the rest of its directory),
// SkipAll ends the walk. Symbolic links are not followed.
func Walk(root ref[string], fn func(path ref[string], info fs.FileInfo, err error) error) error {
	info, err := os.Lstat(root)
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = walk(root, info, fn)
	}
	if err == SkipDir || err == SkipAll {
		return nil
	}
	return err
}
