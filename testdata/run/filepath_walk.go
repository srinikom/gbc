package main

// path/filepath and io/fs (docs/design/0036-files-processes.md decision
// 2): WalkDir in lexical order with SkipDir on a directory and on a file,
// SkipAll, a missing root; Glob; os.FileMode, os.DirEntry and
// os.PathError are io/fs's types and os's errors are io/fs's values;
// fs.FormatDirEntry, fs.ValidPath, filepath.Rel/Abs.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func build() string {
	d, err := os.MkdirTemp(&"", &"walk-*")
	if err != nil {
		panic(err)
	}
	dirs := []string{"a/b", "a/c/deep", "skip/inner", "z"}
	for i := range dirs {
		p := filepath.Join(clone(d), clone(dirs[i]))
		os.MkdirAll(&p, 0o755)
	}
	files := []string{"a/1.txt", "a/b/2.txt", "a/b/3.go", "a/c/deep/4.txt", "skip/5.txt", "skip/inner/6.txt", "z/7.go", "z/8.txt", "top.go"}
	for i := range files {
		p := filepath.Join(clone(d), clone(files[i]))
		os.WriteFile(&p, []byte(files[i])[:], 0o644)
	}
	return d
}

func walk(root ref[string], stopAt ref[string]) {
	err := filepath.WalkDir(root, func(p ref[string], d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Println("  error:", errors.Is(&err, &fs.ErrNotExist))
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			fmt.Println("  . root", d.IsDir())
		} else {
			fmt.Println(" ", rel, fs.FormatDirEntry(&d))
		}
		switch {
		case d.IsDir() && d.Name() == "skip":
			return filepath.SkipDir
		case d.Name() == "2.txt":
			return fs.SkipDir // the rest of a/b
		case rel == *stopAt:
			return filepath.SkipAll
		}
		return nil
	})
	fmt.Println("  walk returned", err != nil)
}

func main() {
	d := build()
	fmt.Println("walk:")
	walk(&d, &"")
	fmt.Println("walk until z:")
	walk(&d, &"z")
	fmt.Println("missing root:")
	missing := filepath.Join(clone(d), "missing")
	walk(&missing, &"")

	fmt.Println("glob:")
	pats := []string{"*.go", "*/*.txt", "a/[bc]/*", "*/*/*.go", "[", "nothing*"}
	for i := range pats {
		pat := filepath.Join(clone(d), clone(pats[i]))
		ms, err := filepath.Glob(&pat)
		var rels []string
		for j := range ms {
			rel, _ := filepath.Rel(&d, &ms[j])
			rels = append(rels, rel)
		}
		fmt.Println(" ", pats[i], rels, err)
	}

	fmt.Println("types:")
	var mode os.FileMode = fs.ModeDir | 0o750
	var fmode fs.FileMode = mode
	fmt.Println(" ", fmode, os.ModePerm == fs.ModePerm, os.ErrNotExist == fs.ErrNotExist)
	es, _ := os.ReadDir(&d)
	var entry fs.DirEntry = take(es[0])
	fmt.Println(" ", entry.Name(), entry.IsDir())
	info, _ := entry.Info()
	var osInfo os.FileInfo = info
	fmt.Println(" ", osInfo.Name(), osInfo.IsDir(), osInfo.Mode().Perm())
	_, err := os.Open(&missing)
	pe, ok := errors.As[*fs.PathError](&err)
	fmt.Println(" ", ok, pe.Op, errors.Is(&err, &fs.ErrNotExist), errors.Is(&err, &os.ErrNotExist))

	fmt.Println("paths:")
	vs := []string{".", "a/b", "/a", "a/../b", "a//b", "", "a/"}
	for i := range vs {
		fmt.Print(" ", fs.ValidPath(&vs[i]))
	}
	fmt.Println()
	abs, err := filepath.Abs(&"x/../y")
	wd, _ := os.Getwd()
	rel, _ := filepath.Rel(&wd, &abs)
	fmt.Println(" ", filepath.IsAbs(&abs), rel, err)
	_, err = filepath.Rel(&"/a", &"b")
	fmt.Println(" ", err)

	os.RemoveAll(&d)
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"errors"
//		"fmt"
//		"io/fs"
//		"os"
//		"path/filepath"
//	)
//
//	func build() string {
//		d, err := os.MkdirTemp("", "walk-*")
//		if err != nil {
//			panic(err)
//		}
//		dirs := []string{"a/b", "a/c/deep", "skip/inner", "z"}
//		for i := range dirs {
//			p := filepath.Join(d, dirs[i])
//			os.MkdirAll(p, 0o755)
//		}
//		files := []string{"a/1.txt", "a/b/2.txt", "a/b/3.go", "a/c/deep/4.txt", "skip/5.txt", "skip/inner/6.txt", "z/7.go", "z/8.txt", "top.go"}
//		for i := range files {
//			p := filepath.Join(d, files[i])
//			os.WriteFile(p, []byte(files[i]), 0o644)
//		}
//		return d
//	}
//
//	func walk(root string, stopAt string) {
//		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
//			if err != nil {
//				fmt.Println("  error:", errors.Is(err, fs.ErrNotExist))
//				return err
//			}
//			rel, _ := filepath.Rel(root, p)
//			if rel == "." {
//				fmt.Println("  . root", d.IsDir())
//			} else {
//				fmt.Println(" ", rel, fs.FormatDirEntry(d))
//			}
//			switch {
//			case d.IsDir() && d.Name() == "skip":
//				return filepath.SkipDir
//			case d.Name() == "2.txt":
//				return fs.SkipDir // the rest of a/b
//			case rel == stopAt:
//				return filepath.SkipAll
//			}
//			return nil
//		})
//		fmt.Println("  walk returned", err != nil)
//	}
//
//	func main() {
//		d := build()
//		fmt.Println("walk:")
//		walk(d, "")
//		fmt.Println("walk until z:")
//		walk(d, "z")
//		fmt.Println("missing root:")
//		missing := filepath.Join(d, "missing")
//		walk(missing, "")
//
//		fmt.Println("glob:")
//		pats := []string{"*.go", "*/*.txt", "a/[bc]/*", "*/*/*.go", "[", "nothing*"}
//		for i := range pats {
//			pat := filepath.Join(d, pats[i])
//			ms, err := filepath.Glob(pat)
//			var rels []string
//			for j := range ms {
//				rel, _ := filepath.Rel(d, ms[j])
//				rels = append(rels, rel)
//			}
//			fmt.Println(" ", pats[i], rels, err)
//		}
//
//		fmt.Println("types:")
//		var mode os.FileMode = fs.ModeDir | 0o750
//		var fmode fs.FileMode = mode
//		fmt.Println(" ", fmode, os.ModePerm == fs.ModePerm, os.ErrNotExist == fs.ErrNotExist)
//		es, _ := os.ReadDir(d)
//		var entry fs.DirEntry = es[0]
//		fmt.Println(" ", entry.Name(), entry.IsDir())
//		info, _ := entry.Info()
//		var osInfo os.FileInfo = info
//		fmt.Println(" ", osInfo.Name(), osInfo.IsDir(), osInfo.Mode().Perm())
//		_, err := os.Open(missing)
//		var pe *fs.PathError
//		ok := errors.As(err, &pe)
//		fmt.Println(" ", ok, pe.Op, errors.Is(err, fs.ErrNotExist), errors.Is(err, os.ErrNotExist))
//
//		fmt.Println("paths:")
//		vs := []string{".", "a/b", "/a", "a/../b", "a//b", "", "a/"}
//		for i := range vs {
//			fmt.Print(" ", fs.ValidPath(vs[i]))
//		}
//		fmt.Println()
//		abs, err := filepath.Abs("x/../y")
//		wd, _ := os.Getwd()
//		rel, _ := filepath.Rel(wd, abs)
//		fmt.Println(" ", filepath.IsAbs(abs), rel, err)
//		_, err = filepath.Rel("/a", "b")
//		fmt.Println(" ", err)
//
//		os.RemoveAll(d)
//	}
