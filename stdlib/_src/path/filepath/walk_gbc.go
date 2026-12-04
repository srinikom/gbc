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
