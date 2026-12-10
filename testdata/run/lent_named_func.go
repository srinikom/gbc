// gocompat

// A parameter of a defined function type that its function only calls,
// or passes on to parameters that are only called, borrows the closure
// (docs/design/0072-translator-corpus-gaps-4.md decision 7o):
// doublestar's doGlobWalk shape, a callback capturing a borrowed
// receiver and a local counter, passed through two levels and called
// from the literal given to fs.WalkDir, and an owning value of the
// defined type lent to the same parameter.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
)

type GlobWalkFunc func(path string, d fs.DirEntry) error

type glob struct {
	prefix string
}

var errStop = errors.New("stop")

func (g *glob) doGlobWalk(fsys fs.FS, pattern string, fn GlobWalkFunc) error {
	if pattern == "" {
		return fn(".", nil)
	}
	return g.walk(fsys, pattern, fn)
}

func (g *glob) walk(fsys fs.FS, suffix string, fn GlobWalkFunc) error {
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, suffix) {
			if err := fn(p, d); err != nil {
				if errors.Is(err, errStop) {
					return fs.SkipAll
				}
				return err
			}
		}
		return nil
	})
}

func (g *glob) run(fsys fs.FS, suffix string, limit int) (int, error) {
	n := 0
	err := g.doGlobWalk(fsys, suffix, func(p string, d fs.DirEntry) error {
		n++
		fmt.Println(g.prefix+p, d != nil && d.IsDir())
		if n == limit {
			return errStop
		}
		return nil
	})
	return n, err
}

func main() {
	fsys := fstest.MapFS{
		"a.go":     {Data: []byte("x")},
		"b/c.go":   {Data: []byte("y")},
		"b/d/e.go": {Data: []byte("z")},
		"d.txt":    {},
	}
	g := &glob{prefix: "> "}
	fmt.Println(g.run(fsys, ".go", 0))
	fmt.Println(g.run(fsys, ".go", 2))
	fmt.Println(g.run(fsys, "", 0))

	var owned GlobWalkFunc = func(p string, d fs.DirEntry) error {
		fmt.Println("owned", p)
		return nil
	}
	fmt.Println(g.doGlobWalk(fsys, "e.go", owned))
	fmt.Println(g.doGlobWalk(fsys, ".txt", owned))
}
